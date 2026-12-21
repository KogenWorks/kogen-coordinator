# Prepare knowledge from a Studio queue item

Slug: knowledge-follows-a-queue-item
Model: not applicable — knowledge.Prepare is a synchronous single-run intake and digest verification with no multi-step state machine.
Acceptance:
- .kogen/intents/knowledge-follows-a-queue-item/acceptance.feature
- features/steps/knowledge-follows-a-queue-item__prepare.js
- features/steps/knowledge-follows-a-queue-item__driver/main.go

`knowledge.Request` gains an optional `QueueItem` string so a caller can prepare product knowledge directly from a Studio queue item without supplying Room decision or asset pins. When `QueueItem` is set, `Workspace`, `Product`, `Server` and `Token` are required just as for pins. `knowledge.Prepare` calls `studio_queue` action `handoff` through the existing authenticated `Request.read` path (passing `product_id` and `id` set to `QueueItem`, with `workspace_id` added by `Request.read`), and requires no decision pin because Studio returns only accepted screens and brand identity.

The handoff reply carries `item`, `sources`, `screens`, `brand` and `brand_identity` (each absent when empty):
- `screens`: entries with `study_id`, `key`, `study_revision`, `direction` and `picture` (`original_filename`, `media_type`, `sha256`, `read`).
- `sources`: cited documents (with `body` and optional `title`/`id`) and cited images (`original_filename`, `media_type`, `sha256`, `read`).
- `brand`: entries with `set_id` and `files` (`path`, `media_type`, `sha256`, `read`).
- `brand_identity`: `sections` with `title` and accepted `body`.

Each file's `read` holds the arguments for the chunked Studio call (defaulting to tool `studio_asset` for screen pictures and cited images, and `studio_brand` for brand files). `Prepare` writes every screen picture and cited image under `cited/<original filename>` inside the snapshot's `knowledge` directory and every brand file under `brand/<set id>/<path>` inside the snapshot's `knowledge` directory. Two pictures sharing one `original_filename` are refused with an error naming both sources. A handoff refusal, unreadable file, invalid chunk or SHA-256 mismatch stops intake with an error naming the file and writes no snapshot or `.kogen/local/knowledge` symlink.

The text shared by `shape.md`, `build.md` and `review.md` gains identical sections for the queue item: each screen's id, accepted direction text and picture path; each cited document's body; each accepted brand identity section; each text brand file inline; and each image file as a line giving its path and telling the reader to open it. All written files enter `manifest.json` digests, and `QueueItem` is recorded with `omitempty`, so `Resume` with `ExpectedDigest` re-reads the handoff and detects changed or damaged files.

Existing pin and asset rules, Canon output, ignored paths, `knowledge-snapshots` layout and behaviour when `QueueItem` is empty remain unchanged.

## Decisions
- Add optional QueueItem string to knowledge.Request and record it in manifest.json with omitempty, requiring Workspace, Product, Server and Token when QueueItem is set and calling studio_queue action handoff through Request.read without requiring decision pins (decision: D1, round 1) (constraint: When QueueItem is empty, manifest.json bytes, pin and asset rules, Canon output, ignored paths and knowledge-snapshots layout stay unchanged) (constraint: Any refusal of studio_queue handoff, unreadable file, chunk error or SHA-256 mismatch stops Prepare with an error naming the file and writes no snapshot or knowledge symlink) (evidence: knowledge/prepare.go; knowledge/studio.go; knowledge/README.md) (source: request)
- Write screen pictures and cited images under knowledge/cited/<original_filename> and brand files under knowledge/brand/<set_id>/<path> inside the snapshot, refusing duplicate picture filenames with an error naming both sources (decision: D2, round 1) (constraint: Validate original_filename and set_id as single local path components and brand file path as a clean local relative path) (constraint: Read each handoff file in chunks through Request.read using the entry read arguments (defaulting to studio_asset for pictures and cited images and studio_brand for brand files) and verify total bytes and SHA-256) (evidence: knowledge/prepare.go; knowledge/studio.go) (source: request)
- Append identical queue-item sections to the shared body of shape.md, build.md and review.md for screens, cited sources, accepted brand identity sections and brand files, and record every queue-item file digest in manifest.json so Resume re-reads the handoff and detects changed or damaged files (decision: D3, round 1) (constraint: Inline text brand files in the shared phase text and render image files as a line giving their relative path and instructing the reader to open the file) (constraint: Record queue-item file digests in manifest.json Files so Resume with ExpectedDigest rejects changed stand-in bytes or modified snapshot files) (evidence: knowledge/prepare.go; knowledge/prepare_test.go) (source: request)

## Source comparison
- Addressed: optional `QueueItem` on `knowledge.Request` requiring `Workspace`, `Product`, `Server` and `Token` when set, reading `studio_queue` action `handoff` through `Request.read` without decision pins (`knowledge/prepare.go`, `knowledge/studio.go`).
- Addressed: handoff keys `item`, `sources`, `screens` (`study_id`, `key`, `study_revision`, `direction`, `picture` with `original_filename`, `media_type`, `sha256`, `read`), `brand` (`set_id`, `files` with `path`, `media_type`, `sha256`, `read`) and `brand_identity` (`sections` with `title`, `body`), each absent when empty.
- Addressed: snapshot files under `cited/<original filename>` and `brand/<set id>/<path>` inside the snapshot's `knowledge` directory, duplicate picture filename refusal naming both sources, SHA-256 and handoff refusal errors naming the file with no snapshot or `knowledge` link published.
- Addressed: shared sections in `shape.md`, `build.md` and `review.md` for screens, cited documents, brand identity, inline text brand files and image open-file lines; manifest digest tracking and `Resume` verification against changed stand-in bytes or tampered files.
- Preserved unchanged: pin and asset rules, Canon output, ignored paths, `knowledge-snapshots` layout and pin-only behaviour when `QueueItem` is empty; no earlier Intent scenarios become false.

## Proof size
`knowledge.Prepare` is an exported Go library function with no CLI entry point or existing Cucumber step in `features/steps/`. A small Go driver (`features/steps/knowledge-follows-a-queue-item__driver/main.go`) is therefore required to host the stand-in Studio `httptest` server, call `knowledge.Prepare`, and report outcomes to the Cucumber steps.

## Tests
- QueueItem intake without pins downloads screen pictures, cited sources, brand identity and brand files into the snapshot and shared phase markdown: table-driven tests in knowledge/prepare_test.go against the package stand-in server (integration)
- QueueItem requires Studio workspace, product, server and token, and refuses handoff errors, unreadable files, SHA-256 mismatches and duplicate picture filenames without publishing a snapshot or knowledge link: negative refusal tests in knowledge/prepare_test.go (integration)
- Resume with ExpectedDigest re-checks the queue item handoff and file digests so changed stand-in bytes or tampered snapshot files are refused: resume verification tests in knowledge/prepare_test.go (integration)
- Requests without QueueItem keep existing pin, asset, Canon, ignored-path and snapshot-layout behavior unchanged: existing tests in knowledge/prepare_test.go (existing)
- End-to-end queue item intake, refusal, resume verification and pin-only preservation through knowledge.Prepare: acceptance scenarios in .kogen/intents/knowledge-follows-a-queue-item/acceptance.feature (scenario)

## Feasibility
- none
