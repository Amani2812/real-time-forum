# TODO — Fix compile errors and validate runtime

## Context
Compilation fails due to undefined types referenced in main.go:
- Comment
- ChatMessage

DB schema (from initDB):
- comments: id, post_id, user_id, content, author_nickname, author_name, created_at
- messages: id, from_user_id, to_user_id, content, timestamp

Frontend expects JSON fields:
- Comment: id, post_id, user_id, content, author_nickname, author_name, created_at
- Chat message: id, from_user_id, to_user_id, content, timestamp

## Steps

- [ ] Define missing structs in main.go under Models:
  - type Comment with JSON tags: id, post_id, user_id, content, author_nickname, author_name, created_at (time.Time)
  - type ChatMessage with JSON tags: id, from_user_id, to_user_id, content, timestamp (time.Time)
- [ ] Build to confirm compile success
  - Command: go run .
- [ ] Manual API/UX smoke test
  - Register, login, create a post, view post detail and comments
  - Add comment (verify JSON fields align)
  - Open Chat tab, select a user, send a message
  - Confirm WebSocket updates arrive and render (from_user_id, timestamp)
- [ ] Admin checks
  - Admin stats and users load
  - Export endpoints return JSON payloads

## Notes
- Ensure struct field names in Go map to the expected snake_case JSON with proper tags so the frontend can access properties like message.from_user_id and comment.created_at.

## Chat Infinite Scroll — Plan and Tasks
Goal: Use the scroll event to load more messages, 10 per batch, without spamming the API.

- [ ] Client state
  - [ ] Add appState.isLoadingMoreMessages (boolean) and appState.lastLoadAt (timestamp) as guards.
- [ ] UI/Render
  - [ ] Remove "Load More Messages" button from renderMessages().
  - [ ] Show a small loader at the top when appState.isLoadingMoreMessages is true.
- [ ] Scroll handler
  - [ ] Attach a scroll listener on the .chat-messages container that triggers when near the top (scrollTop <= 50).
  - [ ] Conditions to fetch: selectedUser exists, hasMoreMessages is true, isLoadingMoreMessages is false, and now - lastLoadAt >= 500ms (throttle).
- [ ] Fetch logic
  - [ ] Keep paging with limit=10 (already supported by backend).
  - [ ] Preserve scroll position when prepending older messages:
        - Record prev scrollHeight and prev scrollTop before fetch.
        - After render with older messages prepended, set scrollTop = newScrollHeight - prevScrollHeight + prevScrollTop.
- [ ] Wiring
  - [ ] In selectUser(), after first page loads, set elements.chatMessages.onscroll = handler (ensure only one listener per selection).
  - [ ] Keep initial scroll-to-bottom for the first page.
- [ ] Testing
- [ ] Verify only one network call per scroll-to-top gesture (guard + throttle).
- [ ] Verify exactly 10 messages are added per batch.
- [ ] Verify scroll position does not jump after older messages are prepended.

## Chat Pagination Hardening — Approved Plan
- [ ] Backend: Clamp chat pagination on server
  - [ ] Ensure page >= 1
  - [ ] Ensure 1 <= limit <= 10 (enforce upper bound 10 regardless of query)
- [ ] Frontend: Debounce scroll handler
  - [ ] Add debounce utility function (300ms default)
  - [ ] Use debounced onscroll for .chat-messages in selectUser()
  - [ ] Keep loadMoreMessages throttle (500ms) and isLoadingMoreMessages guard
- [ ] Testing
  - [ ] Initial load returns 10 messages
  - [ ] Scrolling to top loads next 10 without spamming requests
  - [ ] Commenting on a post still works and appears in modal
