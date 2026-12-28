"""Run the real adapter and account pool with a local, deterministic crawler."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
import sys

ROOT = Path(__file__).resolve().parents[2]

class WorkerTest(unittest.TestCase):
    def test_task_account_and_database(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            source = root / 'source'
            source.mkdir()
            upstream = ROOT.parent / 'media_crawler' / 'MediaCrawlerPro-Python'
            for child in Path(os.environ.get('CRAWLER_SOURCE', upstream)).resolve().iterdir():
                if child.name not in ('main.py', '__pycache__'):
                    (source / child.name).symlink_to(child)
            (source / 'main.py').write_text('''
import config
from pkg.account_pool.pool import AccountPoolManager
from var import media_crawler_db_var
from media_platform.douyin.client import DouYinApiClient
from types import SimpleNamespace
from media_platform.douyin.extractor import DouyinExtractor
import json
import os
DouyinExtractor.extract_aweme_from_dict = lambda self, data: object()
# Capture the parameters at the signing boundary; no platform or sign requests.
async def capture_sign_input(self, uri, params):
    return params
DouYinApiClient._pre_url_params = capture_sign_input
class CrawlerFactory:
    @staticmethod
    def create_crawler(platform):
        assert platform == 'dy'
        return CrawlerFactory()
    async def async_initialize(self):
        pool = AccountPoolManager('dy', config.ACCOUNT_POOL_SAVE_TYPE)
        await pool.async_initialize()
        account = pool.get_active_account()
        assert account.cookies == 'sid=private-fixture'
        assert pool._account_list == []
    async def start(self):
        target = SimpleNamespace(_cookies='UIFID=own-id; UIFID_TEMP=fallback; s_v_web_id=own-fp', _user_agent='test-agent')
        headers = DouYinApiClient._headers.fget(target)
        assert headers['x-tt-argus'] == '1'
        assert headers['uifid'] == 'own-id'
        assert headers['Cookie'] == target._cookies
        params = await DouYinApiClient._pre_url_params(target, '/aweme/v1/web/aweme/detail/', {'aweme_id':'7704183921949315514','fp':'random','verifyFp':'random'})
        assert params == {'aweme_id':'7704183921949315514','uifid':'own-id','fp':'own-fp','verifyFp':'own-fp'}
        target._cookies = 'UIFID_TEMP=second-id; s_v_web_id=second-fp'
        assert DouYinApiClient._headers.fget(target)['uifid'] == 'second-id'
        params = await DouYinApiClient._pre_url_params(target, '/aweme/v1/web/aweme/detail/', {})
        assert params == {'uifid':'second-id','fp':'second-fp','verifyFp':'second-fp'}
        params = await DouYinApiClient._pre_url_params(target, '/aweme/v1/web/history/read/', {'count':20})
        assert params == {'count':20}
        DouyinExtractor().extract_aweme_from_dict({'aweme_id':'fixture','anchor_info':{'extra':json.dumps([{'product_id':'product-fixture','price':0,'category':{'FirstCName':'家居'}}])}})
        db = media_crawler_db_var.get()
        await db.execute("INSERT INTO douyin_aweme (aweme_id, title, add_ts, last_modify_ts, aweme_type, create_time) VALUES ('fixture', 'adapter-test', 0, 0, 'video', 0)")
''')
            task = root / 'task'
            task.mkdir()
            request = dict(platform='dy', operation='detail', keywords='', urls=['7704183921949315514'], max_items=1, comments=False, cookie='sid=private-fixture')
            result = subprocess.run([sys.executable, str(ROOT/'crawler_proxy/script/worker.py'), str(source), str(task)], input=json.dumps(request), text=True, capture_output=True, timeout=30)
            self.assertEqual(result.returncode, 0, (task/'error.json').read_text() if (task/'error.json').exists() else 'worker startup failed')
            subprocess.run([sys.executable, str(ROOT/'crawler_proxy/script/export_results.py'), 'dy', str(task)], check=True)
            rows=json.loads((task/'results.json').read_text())
            self.assertEqual(rows[0]['payload']['aweme_id'], 'fixture')
            self.assertEqual(rows[1]['kind'], 'douyin_products')
            self.assertEqual(rows[1]['payload']['products'][0]['price_raw'], 0)
            self.assertEqual(rows[1]['payload']['products'][0]['category']['FirstCName'], '家居')
            self.assertNotIn('private-fixture', (task/'results.json').read_text())

if __name__ == '__main__':
    unittest.main()
