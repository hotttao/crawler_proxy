"""Port of MediaCrawler origin/dy-only tools/get_product_from_url/extractor.py.

Keep every product; unknown prices stay null rather than becoming zero.
"""
import json
from datetime import datetime, timezone


def extract_products(aweme):
    anchor = aweme.get('anchor_info') or {}
    extra = anchor.get('extra')
    entries = json.loads(extra) if extra else []
    if not isinstance(entries, list):
        raise ValueError('invalid product extra')
    products = []
    for item in entries:
        if not isinstance(item, dict):
            raise ValueError('invalid product entry')
        # Other anchor types may contain metadata unrelated to shopping.
        if not item.get('product_id') and not item.get('promotion_id'):
            continue
        images = item.get('elastic_images') or []
        image = images[0] if images else {}
        category = item.get('category') or {}
        products.append({
            'product_id': str(item.get('product_id') or ''),
            'promotion_id': str(item.get('promotion_id') or ''),
            'title': item.get('title') or '',
            'elastic_title': item.get('elastic_title') or '',
            'image_uri': image.get('uri') or '',
            'image_urls': image.get('url_list') or [],
            'category': {key: category.get(key) or '' for key in ('FirstCName', 'SecondCName', 'ThirdCName', 'FourthCName')},
            'price_raw': item.get('price'),
            'price_unit': None,
        })
    return {'aweme_id': str(aweme['aweme_id']), 'has_product': bool(products), 'products': products, 'observed_at': datetime.now(timezone.utc).isoformat()}
