# The Music

Your own SoundTouch screen, running on the speaker itself.

Based on STR (SoundTouch Reborn), Copyright 2026 Jens Roggenfelder (JRpersonal), https://github.com/JRpersonal/streborn, Apache License 2.0 (see LICENSE and NOTICE). Modified: the start page is ours and STR's own remote is on `/reborn`. Not made by or with Bose.

- `page.html` is the screen. On a normal web address it runs with pretend speakers.
- **Change the screen:** edit `page.html`, run `make.sh page`, push. Every speaker then offers it under "Nieuw scherm klaar" (GitHub can take 5 minutes to show it). No installer needed.
- `publish/version.json` names the newest screen, `publish/pages/` holds them. The phone fetches it and hands it to each speaker; the speaker refuses incomplete or older pages, keeps the one before and returns to it when a new one does not start. `http://<speaker>/back` does that by hand.
- `reborn-v1.23.0.patch` goes onto STR tag `v1.23.0` (commit 5c3bd04) with `git apply`. Make the folder `internal/webui/assets/music` there too.
- **Change the speaker program:** `make.sh installer <that STR checkout>`. GOARM must stay 5. If a page needs something new of the program, raise `musicLevel` and `NEEDS` together.
- `installer/` puts `speaker.bin` on a speaker over wifi, and can put the original back. It only installs on a speaker that runs v1.23.0.
- An official Reborn update replaces the program and this screen with it; the installer then has to be made again for that version.
- Test against the real server with simulated speakers: `MUSIC_LIVE=110s go test -run TestMusicLive ./internal/webui`.
