# HEI-BOT ladder agent (prebuilt binary). The ladder starts it with no
# arguments; it reads ARENA_HOST, ARENA_GAME_ID and ARENA_NAME from the
# environment, joins the game, plays to the end and exits.
FROM gcr.io/distroless/static-debian12:nonroot
COPY agent /agent
ENTRYPOINT ["/agent"]
