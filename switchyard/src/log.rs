//! Lines of the form that the services in Go write: text, or JSON with LOG_FORMAT=json.

use std::{fmt::Display, sync::LazyLock, time::SystemTime};

static JSON: LazyLock<bool> =
    LazyLock::new(|| std::env::var("LOG_FORMAT").is_ok_and(|format| format.eq_ignore_ascii_case("json")));

pub fn warn(message: &str, error: impl Display) {
    write("WARN", message, "", error);
}

pub fn error(message: &str, error: impl Display) {
    write("ERROR", message, "", error);
}

/// An error with the id of its request, which is empty when the caller gave none.
pub fn failed(message: &str, request: &str, error: impl Display) {
    write("ERROR", message, request, error);
}

fn write(level: &str, message: &str, request: &str, error: impl Display) {
    eprintln!("{}", line(*JSON, SystemTime::now(), level, message, request, &error.to_string()));
}

fn line(json: bool, at: SystemTime, level: &str, message: &str, request: &str, error: &str) -> String {
    let time = rfc3339(at);
    if json {
        let mut fields = serde_json::json!({ "time": time, "level": level, "msg": message, "error": error });
        if !request.is_empty() {
            fields["request_id"] = request.into();
        }
        return fields.to_string();
    }
    let request = if request.is_empty() { String::new() } else { format!(" request_id={request:?}") };
    format!("time={time} level={level} msg={message:?} error={error:?}{request}")
}

/// The time in UTC. The days are counted as in "days from civil" by Howard Hinnant, from March on, so that a leap day is
/// the last one of its year.
fn rfc3339(at: SystemTime) -> String {
    let since = at.duration_since(SystemTime::UNIX_EPOCH).unwrap_or_default();
    let seconds = since.as_secs();
    let days = seconds / 86_400 + 719_468;
    let (era, day_of_era) = (days / 146_097, days % 146_097);
    let year_of_era = (day_of_era - day_of_era / 1_460 + day_of_era / 36_524 - day_of_era / 146_096) / 365;
    let day_of_year = day_of_era - (365 * year_of_era + year_of_era / 4 - year_of_era / 100);
    let from_march = (5 * day_of_year + 2) / 153;
    let day = day_of_year - (153 * from_march + 2) / 5 + 1;
    let month = if from_march < 10 { from_march + 3 } else { from_march - 9 };
    let year = year_of_era + era * 400 + u64::from(month <= 2);
    let (hour, minute, second) = (seconds / 3_600 % 24, seconds / 60 % 60, seconds % 60);
    format!("{year:04}-{month:02}-{day:02}T{hour:02}:{minute:02}:{second:02}.{:03}Z", since.subsec_millis())
}

#[cfg(test)]
mod tests {
    use std::time::Duration;

    use super::*;

    #[test]
    fn a_line_has_the_form_of_the_others() {
        let at = SystemTime::UNIX_EPOCH + Duration::from_millis(1_709_210_096_007);
        assert_eq!(
            line(false, at, "WARN", "a \"b\"", "", "c"),
            r#"time=2024-02-29T12:34:56.007Z level=WARN msg="a \"b\"" error="c""#
        );
        let json: serde_json::Value = serde_json::from_str(&line(true, at, "ERROR", "a", "the-request", "c")).unwrap();
        assert_eq!(json["request_id"], "the-request");
        assert_eq!(json["time"], "2024-02-29T12:34:56.007Z");
    }

    #[test]
    fn the_first_and_the_last_day_of_a_year() {
        let day = |days: u64| rfc3339(SystemTime::UNIX_EPOCH + Duration::from_secs(days * 86_400))[..10].to_string();
        assert_eq!(day(0), "1970-01-01");
        assert_eq!(day(364), "1970-12-31");
        assert_eq!(day(11_016), "2000-02-29");
        assert_eq!(day(20_818), "2026-12-31");
        assert_eq!(day(20_819), "2027-01-01");
    }
}
