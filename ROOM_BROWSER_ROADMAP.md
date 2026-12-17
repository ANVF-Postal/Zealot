# Room browser roadmap

## Session and room lifecycle

- One interactive Zealot process has one foreground room and may retain
  memberships in multiple rooms. A switch parks the old socket as **away**,
  rather than disconnecting it. Each socket continues reading packets, so an
  away member receives messages even in a room with daemon history disabled.
- A room-local transcript is in client RAM only. A newcomer to a no-history
  room receives no earlier chat; a returning member retains everything
  received since its first join. A history-enabled room still replays the
  daemon's history for first-time members. Whispers, polls, replies, identity,
  rosters, typing, and room effects must stay scoped to their room.
- Switching does not constitute a departure; an explicit leave or client
  exit releases membership. The last connected member (active or away)
  leaving destroys a non-persistent room. The default destination is displayed
  as "default" but uses the existing internal name "lobby"; it is always
  navigable, not closable, and its history is cleared when genuinely empty.
- No room metadata, transcripts, or unlocked invite credentials persist to
  disk. A stopped daemon loses its rooms; a stopped client loses local
  transcripts and private-room access.
- Keep old client/daemon interoperability: advertise room support in welcome,
  scope packets to their sockets, and keep legacy CLI join-or-create behavior.
  Browser join/create are distinct, and a stale room instance ID must not
  silently join a replacement. Browser control data is not chat history.

## Browser behavior and visual design

- Add [ROOM] to the splash, Ctrl+R and /rooms, with keyboard and mouse controls.
- Room directory on the left, live Room Info on the right, with a draggable
  divider like Themes. Reuse shared row fitting, scrollbar geometry,
  hit-testing, compact-mode detection, and the existing composer as a text
  field rather than adding a second input.
- Directory rows: Name, Online (foreground members), Total (foreground + away),
  History. Click a heading to sort, descending for counts, enabled first for
  history, and alphabetical for ties. Hover uses Mention highlight. Ordinary names use Main
  text, selected names Accent. Private names use Mention highlight as their
  background, selected or not. History Off uses Muted text; On uses Accent.
- Names may contain spaces; existing underscored identifiers display with spaces
  and quoted CLI names normalize to the same identifier.
- Single click selects, double click joins, Enter and dedicated [Join] join.
  Keyboard-only users can sort with N/O/T/H. Creation uses Up/Down or Tab
  to change focus and Left/Right or Enter to adjust options; function keys
  are not required.
  Retain selection by room ID as lists refresh. Compact mode hides the info
  pane; a separate > affordance opens it in the entire chat viewport, and
  Back returns to the list. Resizing back restores the split.
- Room Info shows online count, history, persistence, Private only when true,
  auto-close information, and connected users (first 20, then [Show more]).
  Away names use Muted text and a leading asterisk in monochrome; hitboxes
  must continue to refer to the real username. The Online button remains
  visually unchanged.
- Preserve theme, config and terminal state when switching. Keep drafts
  scoped to a room, or explicitly discard with confirmation; never send an
  old room's draft or reply into another room.

## Persistent rooms (implemented)

- Default persistence off. Persistent rooms stay in daemon RAM when empty.
  History-enabled persistent rooms retain history until closure; no-history
  persistent rooms do not start storing chat on the daemon.
- Optional idle close: start on last membership departure, cancel/reset on
  any join, display deadline/countdown in Room Info. Default 24h when enabled;
  allow an explicit never setting. The UI offers 1h, 24h, 7d, 30d and Never;
  enabling persistence initially selects 24h. A daemon-wide limit of 128
  persistent rooms bounds indefinite empty-room accumulation.
- Ownership uses verified Unix peer user IDs on Linux, macOS and FreeBSD.
  A different display name does not change ownership, and clients sharing
  an OS account share that identity. On transports without peer credentials,
  a random per-room capability is kept only in client RAM; exiting loses it.
  Future work: explicit ownership transfer.
- Owner can close or configure persistence, timeout and closure permissions
  through the Online users panel. Creation may extend closure permission to
  any current member. History policy remains immutable. Confirm closing an
  occupied room and redirect its foreground clients to default; background
  clients release that room without interrupting their current room. Older
  clients will disconnect. Protect stale room IDs.

## Private rooms (later stage)

- Hidden and access-controlled at the daemon, not merely filtered in the UI.
  Enter an invite code to reveal the room; unlocked credentials are RAM-only.
  Generate a strong code with a button or accept a custom strong passphrase
  using the existing composer in an isolated input mode; never send it as chat.
- Use reviewed cryptography rather than ad-hoc obfuscation. Client-side
  authenticated encryption with separate access and encryption credentials is
  the target; the daemon must never receive the content decryption key.
  Custom passphrases need a suitable password derivation/authentication
  design, not direct use as a key. Test unauthorized list/info/join/legacy
  requests and account for metadata, replay, polls, whispers and other
  server-side features before enabling the privacy claim.

## Implementation stages

1. Directory and room-instance protocol; away presence and roster rendering.
2. Tagged connection reads, retained per-room client state, safe foreground
   switching, and cleanup of every connected socket.
3. Directory/Room Info UI with shared layout helpers, compact drill-down,
   refresh, keyboard/mouse navigation; public room creation/explicit leave.
4. In-memory persistence, owner authorization, settings and expiry.
5. Hidden private rooms and invite authorization; authenticated encryption
   and compatibility review.
6. Integration, race, narrow-terminal and mixed-version regression tests.

Keep each stage testable; do not advertise future features before they work.
