# vitals

- The server lives in `server/`; read `server/AGENTS.md` and its `.agents/skills/` before changing it.
- The Android app lives in `android/`; read `android/README.md` before changing it, and run `mise run android:check` after.
- Run `mise run check` before committing.
- Title pull requests as conventional commits (`feat: …`, `fix: …`): they're squash-merged under the title, and release-please reads it for the version and the release notes.
