import unittest
from unittest.mock import patch
import httpx
from douyin_input import resolve_video_ids

ID = '7704183921949315514'
class DouyinInputTest(unittest.IsolatedAsyncioTestCase):
    async def test_share_text_and_short_link(self):
        requests = []
        def respond(request):
            requests.append(request)
            return httpx.Response(302, headers={'location':f'https://www.iesdouyin.com/share/video/{ID}/?tracking=ignored'})
        client = httpx.AsyncClient(transport=httpx.MockTransport(respond))
        with patch('douyin_input.httpx.AsyncClient', return_value=client):
            result = await resolve_video_ids('7.69 p@d.Nj # 生活必备电池 https://v.douyin.com/XRUcmA03DIA/ 复制此链接，打开Dou音'.split())
        self.assertEqual(result, [ID])
        self.assertEqual(len(requests), 1)
        self.assertNotIn('cookie', requests[0].headers)

    async def test_id_full_url_and_modal_id(self):
        self.assertEqual(await resolve_video_ids([ID]), [ID])
        self.assertEqual(await resolve_video_ids([f'https://www.douyin.com/video/{ID}', f'https://www.douyin.com/?modal_id={ID}']), [ID])

    async def test_unrelated_url_is_not_requested(self):
        with self.assertRaises(ValueError):
            await resolve_video_ids(['https://localhost/private'])

if __name__ == '__main__':
    unittest.main()
