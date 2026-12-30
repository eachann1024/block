# Handling note write diagnostics

Block localizes diagnostic messages. Use the tool result and the saved content to decide whether an edit succeeded. Matching a sentence in an error message can break when a label changes.

- **Revision conflict.** Reread the whole note at one revision. Reapply only the intended change against the new text. The built-in AI uses `readPage` and `expectedRevision`. External agents use `read_note` and `expected_revision`.
- **Conflict copy saved.** Retain the copy at the reported path. Compare it with the target before merging. A saved copy does not confirm that the target contains the requested edit.
- **Invalid or truncated mind map comment.** Check the full source for the closing delimiter of `<!-- @map ... -->` and the closing mind map fence. If the original is damaged, preserve it and report the affected node. Removing the comment can lose layout or node metadata.

After a batch interruption, verify each affected note individually before retrying. Replaying an append can duplicate content.
