"""Per-task adapter. Credentials arrive on stdin; the original checkout is read-only."""
import asyncio
import json
import os
from pathlib import Path
import sys

source, directory = map(Path, sys.argv[1:3])
sys.path.insert(0, str(source))
request = json.load(sys.stdin)
os.chdir(directory)
os.umask(0o077)
# Existing db initialization opens schema relative to its working directory.
(directory / "schema").symlink_to(source / "schema", target_is_directory=True)
import config
config.PLATFORM = request["platform"]
config.CRAWLER_TYPE = request["operation"]
config.KEYWORDS = request["keywords"]
config.CRAWLER_MAX_NOTES_COUNT = request["max_items"]
config.ENABLE_GET_COMMENTS = request["comments"]
config.ENABLE_GET_SUB_COMMENTS = False
config.ENABLE_IP_PROXY = False
config.ENABLE_CHECKPOINT = False
config.ENABLE_LOG_FILE = False
config.MAX_CONCURRENCY_NUM = 1
config.USE_CACHE_TYPE = "memory"
config.SAVE_DATA_OPTION = "db"
config.DB_TYPE = "sqlite"
config.SQLITE_DB_PATH = str(directory / "results.sqlite")
config.ACCOUNT_POOL_SAVE_TYPE = "task"
keys = {"dy":"DY_SPECIFIED_ID_LIST","xhs":"XHS_SPECIFIED_NOTE_URL_LIST","bili":"BILI_SPECIFIED_ID_LIST","ks":"KS_SPECIFIED_ID_LIST","wb":"WEIBO_SPECIFIED_ID_LIST","tieba":"TIEBA_SPECIFIED_ID_LIST","zhihu":"ZHIHU_SPECIFIED_ID_LIST"}
setattr(config, keys[config.PLATFORM], request["urls"])
from pkg.tools import utils
# The original logger includes cookie previews. Disable it inside this process.
import logging
logging.disable(logging.CRITICAL)
from loguru import logger
logger.remove()
utils._logger_initialized = True
utils.init_logging_config = lambda *args, **kwargs: None
from pkg.account_pool.pool import AccountPoolManager
from pkg.account_pool.field import AccountInfoModel, AccountStatusEnum
async def load_task_account(self):
    if self._platform_name != request["platform"]:
        raise ValueError("platform mismatch")
    self._account_list = [AccountInfoModel(id=1, account_name="task", status=AccountStatusEnum.NORMAL, cookies=request["cookie"], platform_name=request["platform"])]
AccountPoolManager.async_initialize = load_task_account
import db
from main import CrawlerFactory
# Port MediaCrawler 380b426 and its detail fingerprint fix without editing Pro.
if config.PLATFORM == "dy":
    from media_platform.douyin.client import DouYinApiClient
    original_headers = DouYinApiClient._headers.fget
    def douyin_headers(self):
        headers = original_headers(self)
        cookies = dict(part.strip().split("=", 1) for part in self._cookies.split(";") if "=" in part)
        headers["x-tt-argus"] = "1"
        uifid = cookies.get("UIFID") or cookies.get("UIFID_TEMP", "")
        if uifid:
            headers["uifid"] = uifid
        return headers
    DouYinApiClient._headers = property(douyin_headers)
    original_prepare = DouYinApiClient._pre_url_params
    async def prepare_douyin_detail(self, uri, url_params):
        if uri == "/aweme/v1/web/aweme/detail/":
            cookies = dict(part.strip().split("=", 1) for part in self._cookies.split(";") if "=" in part)
            url_params = dict(url_params, uifid=cookies.get("UIFID") or cookies.get("UIFID_TEMP", ""), verifyFp=cookies.get("s_v_web_id", ""), fp=cookies.get("s_v_web_id", ""))
        return await original_prepare(self, uri, url_params)
    DouYinApiClient._pre_url_params = prepare_douyin_detail
    from media_platform.douyin.extractor import DouyinExtractor
    from douyin_products import extract_products
    import sqlite3
    original_extract = DouyinExtractor.extract_aweme_from_dict
    def extract_with_products(self, aweme):
        result = original_extract(self, aweme)
        if result is not None:
            observation = extract_products(aweme)
            with sqlite3.connect(config.SQLITE_DB_PATH) as connection:
                connection.execute("CREATE TABLE IF NOT EXISTS proxy_product_observations (aweme_id TEXT PRIMARY KEY, payload TEXT NOT NULL)")
                connection.execute("INSERT OR REPLACE INTO proxy_product_observations VALUES (?, ?)", (observation["aweme_id"], json.dumps(observation, ensure_ascii=False)))
        return result
    DouyinExtractor.extract_aweme_from_dict = extract_with_products
async def run():
    if config.PLATFORM == "dy" and config.CRAWLER_TYPE == "detail":
        from douyin_input import resolve_video_ids
        config.DY_SPECIFIED_ID_LIST = await resolve_video_ids(request["urls"])
    await db.init_db()
    try:
        crawler = CrawlerFactory.create_crawler(config.PLATFORM)
        await crawler.async_initialize()
        await crawler.start()
    finally:
        await db.close()
status = 0
try:
    asyncio.run(run())
except Exception as error:
    # Store locations only: exception messages can contain request credentials.
    import traceback
    import httpx
    causes = []
    responses = []
    current = error
    while current is not None:
        trace = current.__traceback__
        while trace is not None:
            response = trace.tb_frame.f_locals.get("response")
            if isinstance(response, httpx.Response):
                responses.append({"status": response.status_code, "content_type": response.headers.get("content-type", "")})
            trace = trace.tb_next
        frames = traceback.extract_tb(current.__traceback__)
        causes.append({"type": type(current).__name__, "frames": [{"file": Path(f.filename).name, "line": f.lineno, "function": f.name} for f in frames]})
        current = current.__cause__ or current.__context__
    (directory / "error.json").write_text(json.dumps({"causes": causes, "responses": responses}))
    status = 1
sys.exit(status)
