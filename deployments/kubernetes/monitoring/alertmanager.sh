#!/bin/sh
# Writes the settings of Alertmanager from its environment, checks them and starts it. Docker dev and clusters both use this.
# A channel without its settings is off, so a cluster can begin with one and get the others later:
#
#   Telegram  TELEGRAM_BOT_TOKEN, TELEGRAM_CHAT_ID
#   Slack     SLACK_WEBHOOK_URL
#   mail      MAIL_TO, MAIL_FROM, SMTP_ADDRESS (host:port), and SMTP_USER with SMTP_PASSWORD. SMTP_TLS=false only for a mock
#   SMS       SMS_URL, SMS_TO, SMS_PAYLOAD, and SMS_TOKEN (sent as "Bearer") or SMS_USER with SMS_PASSWORD. Only for critical
#             alerts, and not when they end. SMS_PAYLOAD is the JSON that the provider wants, with "TO" and "TEXT" where the
#             number and the text go: {"to": "TO", "body": "TEXT"}
#
# HEARTBEAT_URL is asked (POST) every minute while Prometheus and Alertmanager work. It belongs to a service outside of
# the cluster that tells you when nobody asks any more, such as a check of healthchecks.io.
#
# CLUSTER_PEERS (host:port of them all) and POD_IP let several copies tell each alert once.
#
# MOCKS=allowed comes with ../mockhub. Without it an address of mockhub is refused, or real alerts could end there unseen.
#
# GRAFANA_URL, such as https://grafana.example.com, puts a link to the logs of that program and time into the messages.
set -eu
umask 077
to=${ALERTMANAGER_CONFIG:-/tmp/alertmanager.yml}

# A value as text of YAML.
text() { printf "'%s'" "$(printf %s "$1" | sed "s/'/''/g")"; }

# All of a channel or none of it, or a typing error would only show on the day of an alert.
whole() {
  channel=$1; shift; have=0; miss=''
  for name; do
    eval "value=\${$name:-}"
    if [ -n "$value" ]; then have=1; else miss="$miss $name"; fi
  done
  [ -z "$miss" ] && return 0
  [ "$have" = 0 ] || { echo "$channel needs$miss" >&2; exit 1; }
  return 1
}

channels=''
if whole Telegram TELEGRAM_BOT_TOKEN TELEGRAM_CHAT_ID; then channels="$channels telegram"; fi
if whole Slack SLACK_WEBHOOK_URL; then channels="$channels slack"; fi
if whole mail MAIL_TO MAIL_FROM SMTP_ADDRESS; then channels="$channels mail"; fi
sms=''
case ${SMS_TO:-} in *[!0-9+]*) echo "SMS_TO is a number such as +84900000000" >&2; exit 1 ;; esac
if whole SMS SMS_URL SMS_TO SMS_PAYLOAD; then sms=' sms'; fi

[ "${MOCKS:-}" = allowed ] || case "${TELEGRAM_API_URL:-} ${SLACK_WEBHOOK_URL:-} ${SMTP_ADDRESS:-} ${SMS_URL:-}" in
*mockhub*) echo "alerts would end in mockhub, where nobody reads them. Give real addresses, or apply deployments/kubernetes/mockhub" >&2; exit 1 ;;
esac

case ${GRAFANA_URL:-} in
'') ;;
http://* | https://*) case $GRAFANA_URL in *[\"\\\`{}\ ]*) echo "GRAFANA_URL has a sign that no address has" >&2; exit 1 ;; esac ;;
*) echo "GRAFANA_URL begins with https://" >&2; exit 1 ;;
esac

case ${HEARTBEAT_URL:-} in
'' | http://* | https://*) ;;
*) echo "HEARTBEAT_URL begins with https://" >&2; exit 1 ;;
esac

receiver() {
  echo "  - name: $1"; shift
  for channel; do
    case $channel in
    telegram)
      echo "    telegram_configs:"
      echo "      - bot_token: $(text "$TELEGRAM_BOT_TOKEN")"
      echo "        chat_id: $TELEGRAM_CHAT_ID"
      echo "        api_url: $(text "${TELEGRAM_API_URL:-https://api.telegram.org}")"
      echo "        parse_mode: ''"
      echo "        message: '{{ template \"text\" . }}'"
      ;;
    slack)
      echo "    slack_configs:"
      echo "      - api_url: $(text "$SLACK_WEBHOOK_URL")"
      echo "        send_resolved: true"
      echo "        title: '{{ template \"title\" . }}'"
      echo "        title_link: ''"
      echo "        text: '{{ template \"alerts\" . }}{{ template \"logs\" . }}'"
      ;;
    mail)
      echo "    email_configs:"
      echo "      - to: $(text "$MAIL_TO")"
      echo "        from: $(text "$MAIL_FROM")"
      echo "        smarthost: $(text "$SMTP_ADDRESS")"
      echo "        require_tls: ${SMTP_TLS:-true}"
      echo "        send_resolved: true"
      echo "        headers: { Subject: '{{ template \"title\" . }}' }"
      echo "        html: ''"
      echo "        text: '{{ template \"text\" . }}'"
      if [ -n "${SMTP_USER:-}" ]; then
        echo "        auth_username: $(text "$SMTP_USER")"
        echo "        auth_password: $(text "${SMTP_PASSWORD:-}")"
      fi
      ;;
    heartbeat) printf '    webhook_configs: [{ url: %s, send_resolved: false }]\n' "$(text "$HEARTBEAT_URL")" ;;
    sms)
      echo "    webhook_configs:"
      echo "      - url: $(text "$SMS_URL")"
      echo "        send_resolved: false"
      # Alertmanager reads each text again as YAML, which makes a number of +84900000000. With quotes in the text it stays one.
      printf '        payload: '
      printf '%s\n' "$SMS_PAYLOAD" | sed "s/\"TO\"/'\"$SMS_TO\"'/g; s/\"TEXT\"/'{{ template \"sms\" . }}'/g"
      if [ -n "${SMS_TOKEN:-}" ]; then
        echo "        http_config: { authorization: { credentials: $(text "$SMS_TOKEN") } }"
      elif [ -n "${SMS_USER:-}" ]; then
        echo "        http_config: { basic_auth: { username: $(text "$SMS_USER"), password: $(text "${SMS_PASSWORD:-}") } }"
      fi
      ;;
    esac
  done
}

{
  sed '/^receivers:/,$d' "$(dirname "$0")/alertmanager.yml"
  echo "receivers:"
  # shellcheck disable=SC2086 # one word for each channel
  receiver warning $channels
  # shellcheck disable=SC2086
  receiver critical $channels$sms
  # shellcheck disable=SC2086
  receiver heartbeat ${HEARTBEAT_URL:+heartbeat}
} >"$to"

# Templates cannot read the environment.
logs=''
if [ -n "${GRAFANA_URL:-}" ]; then logs='{{ template "link" . }}'; fi
printf '{{ define "grafana" }}%s{{ end }}{{ define "logs" }}%s{{ end }}\n' "${GRAFANA_URL:-}" "$logs" >"${to%.yml}.tmpl"

amtool check-config "$to" >&2
echo "alerts go to:${channels:- nobody}, and critical ones to:$channels$sms" >&2
[ -n "$channels$sms" ] || echo "NOBODY IS TOLD: give a channel its settings, see alertmanager.sh" >&2
[ -n "${HEARTBEAT_URL:-}" ] || echo "no HEARTBEAT_URL: nobody hears of it when all of this is gone" >&2
if [ -n "${CLUSTER_PEERS:-}" ]; then
  set -- --cluster.listen-address=0.0.0.0:9094 --cluster.advertise-address="$POD_IP:9094" --cluster.peer="$CLUSTER_PEERS" "$@"
else
  set -- --cluster.listen-address= "$@"
fi
exec alertmanager --config.file="$to" --storage.path=/alertmanager "$@"
