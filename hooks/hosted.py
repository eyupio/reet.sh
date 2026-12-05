"""The reet cloud price on this site, read from the reet cloud site once per build.

The pages say "One flat price per instance" and send the reader to cloud.reet.sh for the number, because the number
is that site's to change (it is a Stripe Price there, and no amount is written in its repository). Typing it into a
docs page would be a second copy that drifts the day the price moves, with nothing to say so. So it is read from the
page that owns it when this site is built, and the pages that show it take it from ``extra.hosted_price``.

Showing no price is only less persuasive; showing the wrong one is wrong. So the figure is left out, and the pages
fall back to "See pricing", when the page cannot be read, states no price, or states two different ones. Until
cloud.reet.sh switches billing on it states none, so today every build leaves it out. A build that cannot reach that
site still builds: a developer running ``mkdocs serve`` offline should not be stopped by it.
"""

from __future__ import annotations

import html
import http.client
import logging
import re
import urllib.request

log = logging.getLogger("mkdocs.hooks.hosted")

PRICING_URL = "https://cloud.reet.sh/pricing"

# cloud.reet.sh says "£4.95 a month per instance" in a page heading and "£4.95 per month per instance" beside its
# plans. Matching the whole phrase keeps a different charge, say a per-seat one, from being read as this one.
_price = re.compile(r"([£$€])\s?(\d{1,5}(?:\.\d{2})?)\s*(?:/|a|per)\s*month\s+per\s+instance", re.I)
_markup = re.compile(r"<(script|style)\b.*?</\1>|<[^>]+>", re.S | re.I)


def price(page: str) -> str | None:
    """The one monthly price the page states, such as ``£4.95``, or None."""
    text = html.unescape(re.sub(r"\s+", " ", _markup.sub(" ", page)))
    found = {m.group(1) + m.group(2) for m in _price.finditer(text)}
    # A zero is a free month or a typo, not what reet cloud costs.
    return found.pop() if len(found) == 1 and float(next(iter(found))[1:]) > 0 else None


def _get(url: str) -> str | None:
    request = urllib.request.Request(url, headers={"User-Agent": "reet.sh docs build"})
    try:
        with urllib.request.urlopen(request, timeout=10) as resp:
            return resp.read(1_000_000).decode("utf-8", errors="replace")
    except (OSError, ValueError, http.client.HTTPException) as err:
        # Info, not a warning: --strict turns a warning into a failed build, and an offline build is allowed to
        # succeed.
        log.info("%s: %s; the reet cloud pages will say 'See pricing' instead of a figure", url, err)
        return None


def on_config(config):
    page = _get(PRICING_URL)
    config["extra"]["hosted_price"] = price(page) if page else None
    return config


# Where the pages say what reet cloud costs: docs/index.md and docs/cloud.md carry this comment.
MARKER = "<!-- hosted-price -->"


def note(figure: str | None) -> str:
    """The sentence under the calls to action: the figure and where it came from, or where to find the price."""
    link = '<a href="' + PRICING_URL + '">cloud.reet.sh</a>'
    if figure:
        return (
            '<p class="hosted-price"><strong>' + html.escape(figure) + "</strong> a month per instance. Read from "
            + link + " when this site was built.</p>"
        )
    return '<p class="hosted-price">One flat price per instance, set on ' + link + ".</p>"


def on_page_markdown(markdown, page, config, files):
    return markdown.replace(MARKER, note(config["extra"].get("hosted_price")))
