#!/usr/bin/env bash
# Print the current public URL of the news platform.
# The hostname changes on every localhost.run reconnect, so take the LAST
# (most recent) hostname seen in the tunnel log, not the first.
grep -aoE "https://[a-z0-9-]+\.lhr\.life" /var/log/lhr-tunnel.log 2>/dev/null | tail -1
