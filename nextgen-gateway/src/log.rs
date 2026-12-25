//! Lines of the form that the services in Go write.

use std::fmt::Display;

pub fn warn(message: &str, error: impl Display) {
    write("WARN", message, error);
}

pub fn error(message: &str, error: impl Display) {
    write("ERROR", message, error);
}

fn write(level: &str, message: &str, error: impl Display) {
    eprintln!("level={level} msg={message:?} error={:?}", error.to_string());
}
