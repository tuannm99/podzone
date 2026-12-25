# The pages of web/ and editor/ with the proxy in front of the services. Build the pages first: `make edge-image`.
# They cannot be built in here until @metap/ui and @metap/platform-ui are on npm.
FROM caddy:2.10-alpine
# Caddy needs 20 MB, and cleaned up most of the time with the usual 100 (%).
ENV GOGC=400
COPY deployments/edge/Caddyfile /etc/caddy/Caddyfile
COPY web/dist /srv
COPY editor/dist /srv/editor
