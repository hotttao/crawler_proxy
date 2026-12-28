"""Compatibility smoke test: invoke actual SignSrv code with synthetic cookies."""
import logging
import os
from pathlib import Path
import sys
import unittest

upstream = Path(__file__).resolve().parents[4] / 'media_crawler' / 'MediaCrawlerPro-SignSrv'
source = Path(os.environ.get('SIGN_SOURCE', upstream)).resolve()
sys.path.insert(0, str(source))
logging.disable(logging.CRITICAL)
from logic.xhs.xhs_logic import XhsJavascriptSign
from params.xiaohongshu_sign import XhsSignRequest

class SignTest(unittest.IsolatedAsyncioTestCase):
    async def test_login_get_and_keyword_post(self):
        signer = XhsJavascriptSign()
        for uri, data in [('/api/sns/web/v2/user/me', None), ('/api/sns/web/v1/search/notes', {'keyword':'test','page':1,'page_size':1})]:
            result = await signer.sign(XhsSignRequest(uri=uri, data=data, cookies='a1=synthetic-sign-test; webId=synthetic-web-id'))
            self.assertTrue(result.x_s.startswith('XYS_'))
            self.assertTrue(result.x_t)
            self.assertTrue(result.x_s_common)

if __name__ == '__main__':
    unittest.main()
