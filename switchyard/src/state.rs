//! /health, /ready and /metrics. The measures have the names that the services in Go have.

use std::{
    sync::atomic::{AtomicBool, Ordering},
    time::Instant,
};

use http_body_util::Full;
use hyper::{Method, Request, Response, StatusCode, body::Bytes, header};
use prometheus::{Encoder, HistogramVec, IntCounterVec, IntGauge, Registry, TextEncoder, histogram_opts, opts};

pub struct State {
    pub stopping: AtomicBool,
    registry: Registry,
    requests: IntCounterVec,
    duration: HistogramVec,
    running: IntGauge,
}

impl State {
    pub fn new() -> Result<Self, prometheus::Error> {
        let labels = &["method", "route", "status"];
        let state = Self {
            stopping: AtomicBool::new(false),
            registry: Registry::new(),
            requests: IntCounterVec::new(opts!("http_requests_total", "Total HTTP requests handled."), labels)?,
            duration: HistogramVec::new(
                histogram_opts!("http_request_duration_seconds", "HTTP request latency in seconds."),
                labels,
            )?,
            running: IntGauge::new("http_requests_in_flight", "HTTP requests currently being handled.")?,
        };
        state.registry.register(Box::new(prometheus::process_collector::ProcessCollector::for_self()))?;
        state.registry.register(Box::new(state.requests.clone()))?;
        state.registry.register(Box::new(state.duration.clone()))?;
        state.registry.register(Box::new(state.running.clone()))?;
        Ok(state)
    }

    /// Measures a request to a service until the result is dropped, which is after the last byte of the answer.
    pub fn measure(&self, service: &'static str, method: &Method) -> Measure {
        self.running.inc();
        Measure {
            requests: self.requests.clone(),
            duration: self.duration.clone(),
            running: self.running.clone(),
            service,
            // Anybody can make up a method.
            method: match method.as_str() {
                "GET" => "GET",
                "HEAD" => "HEAD",
                "POST" => "POST",
                "PUT" => "PUT",
                "PATCH" => "PATCH",
                "DELETE" => "DELETE",
                "OPTIONS" => "OPTIONS",
                _ => "other",
            },
            begin: Instant::now(),
            status: 499,
        }
    }

    pub fn answer<B>(&self, request: &Request<B>) -> Response<Full<Bytes>> {
        let (status, kind, body) = match (request.method(), request.uri().path()) {
            (&Method::GET, "/health") => (StatusCode::OK, "text/plain", Bytes::from("ok\n")),
            (&Method::GET, "/ready") if self.stopping.load(Ordering::Relaxed) => {
                (StatusCode::SERVICE_UNAVAILABLE, "text/plain", Bytes::from("stopping\n"))
            }
            (&Method::GET, "/ready") => (StatusCode::OK, "text/plain", Bytes::from("ok\n")),
            (&Method::GET, "/metrics") => {
                let mut text = Vec::new();
                match TextEncoder::new().encode(&self.registry.gather(), &mut text) {
                    Ok(()) => (StatusCode::OK, prometheus::TEXT_FORMAT, text.into()),
                    Err(error) => {
                        crate::log::error("metrics", error);
                        (StatusCode::INTERNAL_SERVER_ERROR, "text/plain", Bytes::new())
                    }
                }
            }
            _ => (StatusCode::NOT_FOUND, "text/plain", Bytes::from("not found\n")),
        };
        let mut response = Response::new(Full::new(body));
        *response.status_mut() = status;
        response.headers_mut().insert(header::CONTENT_TYPE, header::HeaderValue::from_static(kind));
        response
    }
}

pub struct Measure {
    requests: IntCounterVec,
    duration: HistogramVec,
    running: IntGauge,
    service: &'static str,
    method: &'static str,
    begin: Instant,
    /// 499 as long as there is none, so for a caller who left.
    pub status: u16,
}

impl Drop for Measure {
    fn drop(&mut self) {
        let status = StatusCode::from_u16(self.status).unwrap_or(StatusCode::OK);
        let labels = [self.method, self.service, status.as_str()];
        self.requests.with_label_values(&labels).inc();
        self.duration.with_label_values(&labels).observe(self.begin.elapsed().as_secs_f64());
        self.running.dec();
    }
}
