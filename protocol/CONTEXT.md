# Worker context

The Go host sets Config.WorkerContext. A zero policy offers all confirmed
facts. ReferencedOnly includes only the exact fact revisions in Task.InputRefs.
With no references that selects no facts. A candidate or superseded fact
can never satisfy a required input. Neither mode imports other conversations.

MaxTokens caps the assembled Worker text. Provide CountTokens for the
model tokenizer, or leave it nil to budget UTF-8 bytes. It does not include
provider framing, native session history or future tool calls. The compiler
reserves the task contract, required facts, accepted dependency results and
verified upstream artifact references first. Optional facts are tried in
stable database order and dropped whole. If required input cannot fit, no
Run starts. PreviewContext reports the error. Adjust the budget before
restarting or narrow the inputs after review.

Dispatch rechecks the input set and selected revisions in the authorization
transaction. The task.dispatched event records the source IDs, confirmation
basis, revisions, upstream attempts, artifact IDs, omissions, size, unit
and prompt digest. It excludes the raw prompt. The preview is advisory
because workspace preparation and intervening edits can change the prompt.
