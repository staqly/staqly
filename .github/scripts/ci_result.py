"""Check that CI completed every job selected for this change."""
import json
import os
import sys

# The keys are the jobs in passed.needs. Each runs when any of its selection flags is true.
JOBS = {
    'api': ('api',), 'api-httpapi': ('api',), 'api-postgres': ('api',), 'cli': ('cli',),
    'dashboard': ('dashboard', 'admin'), 'docs': ('docs',), 'js': ('web', 'packages', 'sdk_ts'),
    'sdk-python': ('sdk_py',), 'e2e': ('e2e',), 'security': ('security',),
}


def passed(needs, draft=False):
    if any(job['result'] in ('failure', 'cancelled') for job in needs.values()):
        return False
    selection = needs['changes']
    if draft and selection['result'] == 'skipped':
        return True
    flags = selection.get('outputs', {})
    if selection['result'] != 'success' or set(needs) != {'changes', *JOBS}:
        return False
    for job, group in JOBS.items():
        if any(flags.get(flag) not in ('true', 'false') for flag in group):
            print(f'{job}: missing or invalid selection')
            return False
        if any(flags[flag] == 'true' for flag in group) and needs[job]['result'] != 'success':
            print(f"{job}: selected but {needs[job]['result']}")
            return False
    return True


if __name__ == '__main__':
    sys.exit(0 if passed(json.loads(os.environ['NEEDS']), os.environ['DRAFT'] == 'true') else 1)
