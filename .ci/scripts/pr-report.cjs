const { execFileSync } = require('node:child_process');
const { readFileSync } = require('node:fs');

const repo = 'GoogleCloudPlatform/magic-modules';
const api = `repos/${repo}`;
const contexts = new Map([
  ['override-breaking-change', 'terraform-provider-breaking-change-test'],
  ['override-missing-service-labels', 'terraform-provider-missing-service-labels'],
]);

function readRelay(run, exec) {
  const name = `pr-${run.run_attempt}`;
  const listing = JSON.parse(exec('gh', ['api',
    `${api}/actions/runs/${run.id}/artifacts?name=${name}&per_page=2`]));
  const artifact = listing.artifacts[0];
  if (listing.total_count !== 1 || listing.artifacts.length !== 1 ||
      artifact.name !== name || artifact.expired || artifact.size_in_bytes > 16384 ||
      !Number.isSafeInteger(artifact.id) || artifact.workflow_run?.id !== run.id) return;

  // Never extract files into the workspace. Bound both the download and decoded data.
  const zip = exec('gh', ['api', `${api}/actions/artifacts/${artifact.id}/zip`],
    { maxBuffer: 16384, timeout: 30000 });
  const json = execFileSync('python3', ['-I', '-c', `
import io, sys, zipfile
with zipfile.ZipFile(io.BytesIO(sys.stdin.buffer.read())) as archive:
    if archive.namelist() != ['pr.json']:
        sys.exit(1)
    entry = archive.getinfo('pr.json')
    if entry.file_size > 4096 or entry.compress_type not in (0, 8):
        sys.exit(1)
    sys.stdout.buffer.write(archive.read(entry))
`], { input: zip, env: { PATH: process.env.PATH }, maxBuffer: 4096, timeout: 5000, stdio: 'pipe' });
  return JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(json));
}

function report(workflow, event, exec = execFileSync) {
  if (event.repository?.full_name !== repo) return;
  const review = workflow === 'request-reviewer';
  const run = event.workflow_run;
  let number, base, action, label;
  if (run) {
    if (run.event !== 'pull_request' || run.conclusion !== 'success' ||
        run.path !== `.github/workflows/${workflow}.yml` ||
        run.repository?.full_name !== repo || !run.head_repository?.id ||
        !run.head_branch || !/^[a-f0-9]{40}$/.test(run.head_sha)) return;

    // Fork runs can have no PR association. Treat the relay as a lookup hint only.
    const relay = readRelay(run, exec);
    if (!relay || relay.repo !== run.head_repository.id || relay.head !== run.head_branch ||
        relay.sha !== run.head_sha || typeof relay.base !== 'string' ||
        Object.keys(relay).length !== (review ? 6 : 7)) return;
    ({ number, base, action, label } = relay);
    if (review && !['opened', 'ready_for_review', 'reopened', 'synchronize'].includes(action)) return;
    if (!review && (!contexts.has(label) || !['labeled', 'unlabeled'].includes(action))) return;
    if (run.pull_requests?.length && (run.pull_requests.length !== 1 ||
        run.pull_requests[0].number !== number || run.pull_requests[0].base.ref !== base)) return;
  } else {
    if (!review || event.action !== 'created' || !event.issue?.pull_request ||
        event.issue.state !== 'open' || event.issue.draft ||
        event.comment?.user?.login !== event.issue.user.login) return;
    number = event.issue.number;
  }

  if (!Number.isSafeInteger(number) || number < 1) return;
  const path = `${api}/pulls/${number}`;
  const pr = JSON.parse(exec('gh', ['api', path], { maxBuffer: 4 * 1024 * 1024 }));
  if (pr.number !== number || pr.state !== 'open' || pr.base.repo.full_name !== repo ||
      !pr.head.repo || !pr.user.login) return;
  if (run) {
    if (pr.base.ref !== base || !/^(main|FEATURE-BRANCH-[^/]*)$/.test(base) ||
        pr.head.repo.id !== run.head_repository.id ||
        pr.head.repo.full_name !== run.head_repository.full_name ||
        pr.head.ref !== run.head_branch || pr.head.sha !== run.head_sha) return;
  } else if (event.comment.user.login !== pr.user.login) return;

  if (review) {
    if (pr.draft !== false) return;
    const reviewers = new Map([
      ['copybara-service', ['melinath']],
      ['modular-apprentice', ['ScottSuarez', 'slevenick']],
    ]).get(pr.user.login);
    if (reviewers) {
      exec('gh', ['api', `${path}/requested_reviewers`, '-X', 'POST', '--input', '-'],
        { input: JSON.stringify({ reviewers }) });
    } else {
      exec('.ci/magician/magician', ['request-reviewer', String(number)], { stdio: 'inherit' });
    }
  } else {
    const applied = pr.labels.some(item => item.name === label);
    if (applied !== (action === 'labeled')) return;
    exec('gh', ['api', `${api}/statuses/${pr.head.sha}`, '-X', 'POST', '--input', '-'], {
      input: JSON.stringify({
        context: contexts.get(label),
        state: applied ? 'success' : 'failure',
        description: `${label} ${applied ? 'applied' : 'removed'}`,
      }),
    });
  }
}

module.exports = report;
if (require.main === module) {
  report(process.argv[2], JSON.parse(readFileSync(process.env.GITHUB_EVENT_PATH)));
}
