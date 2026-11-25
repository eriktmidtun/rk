# Content lives outside /home so the overlay never states ownership for
# /home or /home/agent, which would override the base's.
FROM scratch
COPY content/settings.json /usr/local/share/claude-home/settings.json
COPY --chmod=755 content/statusline.sh /usr/local/share/claude-home/statusline.sh
COPY content/skills/ /usr/local/share/claude-home/skills/
