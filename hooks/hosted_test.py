"""How hooks/hosted.py reads the reet cloud price.

The figure on the docs pages is whatever cloud.reet.sh states, so the reader must take exactly one monthly
per-instance price and refuse everything else: a wrong price on a marketing page is worse than none.

Run with: python3 -m unittest discover -s hooks -p '*_test.py'
"""

from __future__ import annotations

import http.client
import io
import os
import sys
import unittest
import unittest.mock
import urllib.error

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import hosted  # noqa: E402


class PriceTests(unittest.TestCase):
    def test_reads_the_pricing_heading(self):
        page = "<h1>£4.95 a month per instance. <span>Unlimited machines.</span></h1>"
        self.assertEqual(hosted.price(page), "£4.95")

    def test_reads_the_landing_wording_split_across_tags(self):
        page = "<p><strong>£4.95</strong>\n per month per instance. Your machines stay yours.</p>"
        self.assertEqual(hosted.price(page), "£4.95")

    def test_a_whole_amount_has_no_decimals(self):
        self.assertEqual(hosted.price("<h1>£49 a month per instance.</h1>"), "£49")

    def test_the_same_price_stated_twice_is_one_price(self):
        page = "<h1>£4.95 a month per instance</h1><p>£4.95 per month per instance</p>"
        self.assertEqual(hosted.price(page), "£4.95")

    def test_two_different_prices_are_left_out(self):
        page = "<p>£4.95 a month per instance</p><p>£9 a month per instance</p>"
        self.assertIsNone(hosted.price(page))

    def test_a_charge_that_is_not_per_instance_is_left_out(self):
        self.assertIsNone(hosted.price("<p>£4.95 a month per seat</p>"))
        self.assertIsNone(hosted.price("<p>£4.95 a year per instance</p>"))

    def test_a_zero_price_is_left_out(self):
        self.assertIsNone(hosted.price("<p>£0 a month per instance for the first month</p>"))
        self.assertIsNone(hosted.price("<p>£0.00 per month per instance</p>"))

    def test_a_price_in_a_script_is_ignored(self):
        self.assertIsNone(hosted.price("<script>var p='£4.95 a month per instance'</script>"))

    def test_the_page_today_states_no_price(self):
        page = "<h1>One flat price per instance. <span>Unlimited machines.</span></h1><a>See pricing</a>"
        self.assertIsNone(hosted.price(page))


class BuildTests(unittest.TestCase):
    def test_an_unreachable_site_leaves_the_figure_out_and_does_not_warn(self):
        with unittest.mock.patch("urllib.request.urlopen", side_effect=urllib.error.URLError("offline")):
            with self.assertLogs("mkdocs.hooks.hosted", level="INFO") as logged:
                config = hosted.on_config({"extra": {}})
        self.assertIsNone(config["extra"]["hosted_price"])
        # --strict fails a build on a warning; an offline build must still pass.
        self.assertEqual([r.levelname for r in logged.records], ["INFO"])

    def test_a_cut_off_reply_leaves_the_figure_out_and_does_not_fail_the_build(self):
        for err in (http.client.IncompleteRead(b"<h1>"), http.client.BadStatusLine("")):
            with unittest.mock.patch("urllib.request.urlopen", side_effect=err):
                with self.assertLogs("mkdocs.hooks.hosted", level="INFO"):
                    config = hosted.on_config({"extra": {}})
            self.assertIsNone(config["extra"]["hosted_price"])

    def test_a_page_with_one_price_sets_it(self):
        body = io.BytesIO(b"<h1>\xc2\xa34.95 a month per instance.</h1>")
        body.__enter__ = lambda self: self  # urlopen is used as a context manager
        body.__exit__ = lambda self, *args: False
        with unittest.mock.patch("urllib.request.urlopen", return_value=body):
            config = hosted.on_config({"extra": {}})
        self.assertEqual(config["extra"]["hosted_price"], "£4.95")


class PageTests(unittest.TestCase):
    def test_a_known_price_is_shown_with_where_it_came_from(self):
        text = hosted.note("£4.95")
        self.assertIn("<strong>£4.95</strong> a month per instance", text)
        self.assertIn("Read from", text)
        self.assertIn(hosted.PRICING_URL, text)

    def test_no_price_says_where_to_find_it_and_shows_no_figure(self):
        text = hosted.note(None)
        self.assertIn("set on", text)
        self.assertIn(hosted.PRICING_URL, text)
        self.assertNotIn("£", text)
        self.assertNotIn("<strong>", text)

    def test_the_marker_is_replaced_wherever_a_page_carries_it(self):
        config = {"extra": {"hosted_price": "£4.95"}}
        page = "one\n" + hosted.MARKER + "\ntwo\n" + hosted.MARKER + "\n"
        out = hosted.on_page_markdown(page, None, config, None)
        self.assertNotIn(hosted.MARKER, out)
        self.assertEqual(out.count("£4.95"), 2)

    def test_a_page_without_the_marker_is_untouched(self):
        self.assertEqual(hosted.on_page_markdown("plain", None, {"extra": {}}, None), "plain")

    def test_a_build_that_set_no_price_leaves_it_out(self):
        out = hosted.on_page_markdown(hosted.MARKER, None, {"extra": {}}, None)
        self.assertNotIn("£", out)


if __name__ == "__main__":
    unittest.main()
