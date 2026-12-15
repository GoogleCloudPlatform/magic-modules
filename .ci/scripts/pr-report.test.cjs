const test = require('node:test');
const assert = require('node:assert/strict');
const report = require('./pr-report.cjs');

function fixture(workflow = 'request-reviewer') {
  const repository = { full_name: 'GoogleCloudPlatform/magic-modules' };
  const pr = {
    number: 42, state: 'open', draft: false, user: { login: 'author' }, labels: [],
    base: { repo: repository, ref: 'FEATURE-BRANCH-1' },
    head: { repo: { id: 7, full_name: 'author/fork' }, ref: 'topic', sha: 'a'.repeat(40) },
  };
  const run = {
    repository, event: 'pull_request', conclusion: 'success', pull_requests: [],
    path: `.github/workflows/${workflow}.yml`, id: 123, run_attempt: 2,
    head_repository: { ...pr.head.repo }, head_branch: pr.head.ref, head_sha: pr.head.sha,
  };
  const event = { repository, workflow_run: run };
  const relay = { number: 42, action: 'opened', base: pr.base.ref, head: pr.head.ref,
    sha: pr.head.sha, repo: pr.head.repo.id };
  const artifact = { id: 99, name: 'pr-2', workflow_run: { id: 123 }, size_in_bytes: 300 };
  const listing = { total_count: 1, artifacts: [artifact] };
  function writes() {
    const calls = [];
    report(workflow, event, (cmd, args, opts) => {
      if (cmd === 'gh' && args.length === 2) {
        if (args[1].endsWith('/runs/123/artifacts?name=pr-2&per_page=2')) return JSON.stringify(listing);
        if (args[1].endsWith('/artifacts/99/zip')) {
          return require('node:child_process').execFileSync('python3', ['-I', '-c', `
import zipfile, sys
with zipfile.ZipFile(sys.stdout.buffer, 'w', zipfile.ZIP_DEFLATED) as archive:
    archive.writestr('pr.json', sys.stdin.buffer.read())
`], { input: JSON.stringify(relay) });
        }
        assert.equal(args[1], `repos/${repository.full_name}/pulls/42`);
        return JSON.stringify(pr);
      }
      calls.push({ cmd, args, body: opts.input && JSON.parse(opts.input) });
    });
    return calls;
  }
  return { pr, run, event, writes, relay, listing, artifact };
}

test('fork without associations uses the live author for reviewer routing', () => {
  const { pr, writes } = fixture();
  assert.deepEqual(writes()[0].args, ['request-reviewer', '42']);
  pr.user.login = 'copybara-service';
  assert.deepEqual(writes()[0].body.reviewers, ['melinath']);
  pr.user.login = 'modular-apprentice';
  assert.deepEqual(writes()[0].body.reviewers, ['ScottSuarez', 'slevenick']);
});

test('ignore stale, unrelated, ambiguous or ineligible runs', () => {
  for (const change of [
    ({ pr }) => pr.head.repo.id++,
    ({ pr }) => pr.head.ref = 'other',
    ({ pr }) => pr.head.sha = 'b'.repeat(40),
    ({ pr }) => pr.base.ref = 'main',
    ({ pr }) => pr.state = 'closed',
    ({ pr }) => pr.draft = true,
    ({ run }) => run.pull_requests = [{ number: 23 }],
    ({ run }) => run.pull_requests = [{ number: 42 }, { number: 43 }],
    ({ run }) => run.conclusion = 'failure',
    ({ run }) => run.event = 'push',
    ({ run }) => run.path = 'other.yml',
    ({ relay }) => relay.sha = 'c'.repeat(40),
    ({ relay }) => relay.repo++,
    ({ relay }) => relay.head = 'other',
    ({ relay }) => relay.extra = true,
    ({ artifact }) => artifact.workflow_run.id++,
    ({ artifact }) => artifact.name = 'pr-1',
    ({ artifact }) => artifact.size_in_bytes = 20000,
    ({ listing }) => listing.total_count++,
  ]) {
    const f = fixture();
    change(f);
    assert.deepEqual(f.writes(), [], String(change));
  }
});

test('reject oversized decoded data before looking up a PR', () => {
  const { relay, writes } = fixture();
  relay.head = 'x'.repeat(4097);
  assert.throws(writes, /Command failed/);
});

test('status follows live labels and rejects outdated hints', () => {
  const { pr, relay, writes } = fixture('override-labels');
  relay.action = 'labeled';
  relay.label = 'override-breaking-change';
  assert.deepEqual(writes(), []);
  pr.labels.push({ name: 'override-breaking-change' });
  assert.equal(writes()[0].body.state, 'success');
  relay.action = 'unlabeled';
  assert.deepEqual(writes(), []);
  relay.label = 'override-missing-service-labels';
  assert.deepEqual(writes()[0].body, {
    state: 'failure', context: 'terraform-provider-missing-service-labels',
    description: 'override-missing-service-labels removed',
  });
});

test('only author comments on open, ready PRs request review', () => {
  const { pr, event, writes } = fixture();
  delete event.workflow_run;
  event.action = 'created';
  event.issue = { ...pr, pull_request: {} };
  event.comment = { user: { login: 'other' } };
  assert.deepEqual(writes(), []);
  event.comment.user.login = 'author';
  assert.equal(writes().length, 1);
  pr.draft = true;
  assert.deepEqual(writes(), []);
});
