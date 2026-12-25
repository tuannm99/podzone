//! The settings, from the environment.

use std::{collections::HashMap, time::Duration};

use hyper::http::uri::Authority;

/// The cell that serves whoever is in no other one.
pub const DEFAULT_CELL: &str = "default";

/// A service that every cell has.
#[derive(Debug)]
pub struct Service {
    pub name: &'static str,
    pub port: u16,
    /// Its address in each cell.
    pub cells: HashMap<String, Authority>,
}

#[derive(Debug)]
pub struct Config {
    pub list: tokio_postgres::Config,
    pub services: Vec<Service>,
    pub shutdown_delay: Duration,
}

impl Config {
    pub fn from_env() -> Result<Self, String> {
        Self::from(|key| std::env::var(key).ok().filter(|value| !value.is_empty()))
    }

    pub fn from(get: impl Fn(&str) -> Option<String>) -> Result<Self, String> {
        let require = |key: &str| get(key).ok_or_else(|| format!("{key} is required"));
        let mut cells = vec![DEFAULT_CELL.to_string()];
        for name in get("TENANT_CELLS").unwrap_or_default().split(',').map(str::trim) {
            if !name.is_empty() && !cells.iter().any(|cell| cell == name) {
                cells.push(name.to_string());
            }
        }
        let mut services = Vec::new();
        for (name, port, setting) in [
            ("podzone", 4001, "PODZONE_URL"),
            ("storefront", 4002, "STOREFRONT_URL"),
            ("checkout", 4004, "CHECKOUT_URL"),
        ] {
            // Without it nobody can order, and all else works.
            if setting == "CHECKOUT_URL" && get(setting).is_none() {
                continue;
            }
            let mut at = HashMap::new();
            for cell in &cells {
                let key = match cell.as_str() {
                    DEFAULT_CELL => setting.to_string(),
                    other => format!("{setting}_{}", other.to_uppercase()),
                };
                at.insert(cell.clone(), address(&key, &require(&key)?)?);
            }
            services.push(Service { name, port, cells: at });
        }
        let delay = get("SHUTDOWN_DELAY_SECONDS").unwrap_or_else(|| "0".into());
        Ok(Self {
            list: list(&require("TENANT_MANAGER_DATABASE_URL")?)?,
            services,
            shutdown_delay: Duration::from_secs(delay.parse().map_err(|_| "SHUTDOWN_DELAY_SECONDS is no number")?),
        })
    }
}

fn address(key: &str, value: &str) -> Result<Authority, String> {
    let host = value.strip_prefix("http://").map(|rest| rest.trim_end_matches('/'));
    host.and_then(|host| host.parse().ok()).ok_or_else(|| format!("{key} is not like http://podzone:4001"))
}

/// The same address as for the services in Go, which has settings of their pool too.
fn list(address: &str) -> Result<tokio_postgres::Config, String> {
    let (start, query) = address.split_once('?').unwrap_or((address, ""));
    let query: Vec<_> = query.split('&').filter(|part| !part.starts_with("pool_")).collect();
    // The error could name a part of the address, with the password.
    let config: tokio_postgres::Config = format!("{start}?{}", query.join("&"))
        .parse()
        .map_err(|_| "TENANT_MANAGER_DATABASE_URL is no address of a Postgres")?;
    if config.get_ssl_mode() == tokio_postgres::config::SslMode::Require {
        return Err("TENANT_MANAGER_DATABASE_URL: only PgBouncer inside the cluster, with sslmode=disable".into());
    }
    Ok(config)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn with(changes: &[(&str, &str)]) -> Result<Config, String> {
        let mut all = HashMap::from([
            (
                "TENANT_MANAGER_DATABASE_URL",
                "postgres://a:b%40c@pgbouncer:6432/tenant_manager?sslmode=disable&pool_max_conns=2",
            ),
            ("PODZONE_URL", "http://podzone:4001"),
            ("STOREFRONT_URL", "http://storefront:4002/"),
        ]);
        all.extend(changes.iter().copied());
        Config::from(|key| all.get(key).map(|value| value.to_string()))
    }

    #[test]
    fn each_cell_has_an_address_of_each_service() {
        let config = with(&[]).unwrap();
        assert_eq!(config.list.get_password(), Some(&b"b@c"[..]));
        assert_eq!(config.services.len(), 2, "no checkout");
        assert_eq!(config.services[1].cells[DEFAULT_CELL], "storefront:4002");

        assert_eq!(with(&[("TENANT_CELLS", "b")]).unwrap_err(), "PODZONE_URL_B is required");
        let two = [
            ("TENANT_CELLS", "default, b"),
            ("PODZONE_URL_B", "http://podzone-b:4001"),
            ("STOREFRONT_URL_B", "http://storefront-b:4002"),
        ];
        assert_eq!(with(&two).unwrap().services[0].cells["b"], "podzone-b:4001");
        assert!(with(&[("PODZONE_URL", "podzone:4001")]).is_err());
        let secret = with(&[("TENANT_MANAGER_DATABASE_URL", "postgres://a:secret@:x")]).unwrap_err();
        assert!(!secret.contains("secret"), "{secret}");
    }
}
