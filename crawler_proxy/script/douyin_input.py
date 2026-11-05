"""Normalize user-provided Douyin targets before calling the ID-only kernel."""
import re
from urllib.parse import urlparse, urljoin, parse_qs
import httpx


async def resolve_video_ids(values):
    text = ' '.join(values)
    targets = re.findall(r'https?://[^\s<>"，。！）]+', text)
    if not targets:
        targets = text.split()
    ids = []
    async with httpx.AsyncClient(timeout=15, follow_redirects=False, trust_env=False) as client:
        for target in targets:
            if re.fullmatch(r'\d{15,25}', target):
                ids.append(target)
                continue
            url = urlparse(target)
            if url.hostname == 'v.douyin.com' and url.scheme == 'https':
                response = await client.get(target, headers={'User-Agent': 'Mozilla/5.0'})
                if not response.is_redirect:
                    response.raise_for_status()
                target = urljoin(target, response.headers.get('location', ''))
                url = urlparse(target)
            if url.scheme != 'https' or url.hostname not in ('www.douyin.com', 'douyin.com', 'www.iesdouyin.com', 'iesdouyin.com'):
                raise ValueError('unsupported Douyin target')
            match = re.search(r'/(?:video|note)/(\d{15,25})(?:/|$)', url.path)
            video_id = match.group(1) if match else parse_qs(url.query).get('modal_id', [''])[0]
            if not re.fullmatch(r'\d{15,25}', video_id):
                raise ValueError('Douyin video ID missing')
            ids.append(video_id)
    if not ids:
        raise ValueError('Douyin target missing')
    return list(dict.fromkeys(ids))
