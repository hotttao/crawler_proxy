import json
import unittest
from douyin_products import extract_products

class ProductTest(unittest.TestCase):
    def test_all_products_categories_and_missing_prices(self):
        data = extract_products({'aweme_id':'video', 'anchor_info':{'extra':json.dumps([
            {'product_id':'one', 'promotion_id':'cart', 'title':'battery', 'price':0, 'elastic_images':[{'uri':'image-key','url_list':['https://example.com/image.jpg']}], 'category':{'FirstCName':'家居','FourthCName':'电池'}},
            {'product_id':'two'}
        ])}})
        self.assertTrue(data['has_product'])
        self.assertEqual(len(data['products']),2)
        self.assertEqual(data['products'][0]['price_raw'],0)
        self.assertIsNone(data['products'][1]['price_raw'])
        self.assertIsNone(data['products'][0]['price_unit'])
        self.assertEqual(data['products'][0]['image_uri'],'image-key')
        self.assertEqual(data['products'][0]['category']['FourthCName'],'电池')

    def test_no_cart(self):
        self.assertEqual(extract_products({'aweme_id':'video'})['products'], [])

    def test_broken_extra_is_not_no_cart(self):
        with self.assertRaises(ValueError):
            extract_products({'aweme_id':'video','anchor_info':{'extra':'broken'}})
