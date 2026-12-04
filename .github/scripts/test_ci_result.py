import unittest

from ci_result import JOBS, passed


class CIResultTest(unittest.TestCase):
    def setUp(self):
        flags = {flag: 'false' for group in JOBS.values() for flag in group}
        self.needs = {job: {'result': 'skipped'} for job in JOBS}
        self.needs['changes'] = {'result': 'success', 'outputs': flags}

    def test_only_a_draft_can_skip_selection(self):
        self.needs['changes']['result'] = 'skipped'
        self.assertTrue(passed(self.needs, draft=True))
        self.assertFalse(passed(self.needs, draft=False))

    def test_unaffected_jobs_and_every_selected_job(self):
        self.assertTrue(passed(self.needs))
        for job, flags in JOBS.items():
            for flag in flags:
                with self.subTest(job=job, flag=flag):
                    self.needs['changes']['outputs'][flag] = 'true'
                    for name, group in JOBS.items():
                        self.needs[name]['result'] = 'success' if flag in group else 'skipped'
                    self.assertTrue(passed(self.needs))
                    self.needs[job]['result'] = 'skipped'
                    self.assertFalse(passed(self.needs))
                    self.needs['changes']['outputs'][flag] = 'false'

    def test_absent_selection_failure_and_cancellation(self):
        del self.needs['changes']['outputs']['api']
        self.assertFalse(passed(self.needs))
        self.needs['changes']['outputs']['api'] = 'false'
        for result in ('failure', 'cancelled'):
            self.needs['api']['result'] = result
            self.assertFalse(passed(self.needs))
