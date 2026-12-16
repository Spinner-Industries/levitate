// Who the issue workflows take direction from. On a public repository
// anyone can open an issue, title it "Epic: …", write "Blocked by: #N" in it,
// or file it from a template that labels it `bug`. Automation treats `ready`
// as a maintainer's decision to start work, so a
// workflow that adds a label on the strength of an issue's own text must first
// check who wrote it:
//   .github/workflows/dependency-gate.yml     (`ready` for "Blocked by: #N")
//   .github/workflows/promote-dependents.yml  (`ready` for "Depends on #N")
//   .github/workflows/epic-label.yml          (`epic` for "Epic: …")
//   .github/workflows/bug-ready.yml           (`ready` for `bug`)
//
// Trusted: a maintainer, or a GitHub App — only an App installed on this
// repository can write an issue here as a Bot. Tested in trust.test.js.

// GitHub's author_association values for people with write access or more.
const TRUSTED_ASSOCIATIONS = ['OWNER', 'MEMBER', 'COLLABORATOR'];

// Repository permission levels that can push (getCollaboratorPermissionLevel).
const WRITE_PERMISSIONS = ['admin', 'maintain', 'write'];

function trustedAuthor(issue) {
  const association = (issue?.author_association || '').toUpperCase();
  return TRUSTED_ASSOCIATIONS.includes(association) || issue?.user?.type === 'Bot';
}

// Whether the event's sender can write to the repository. `permissionOf(login)`
// resolves to the sender's permission level; a failed lookup counts as no.
async function senderCanWrite(sender, permissionOf) {
  if (!sender) return false;
  if (sender.type === 'Bot') return true;
  try {
    return WRITE_PERMISSIONS.includes(await permissionOf(sender.login));
  } catch {
    return false;
  }
}

module.exports = { TRUSTED_ASSOCIATIONS, WRITE_PERMISSIONS, trustedAuthor, senderCanWrite };
