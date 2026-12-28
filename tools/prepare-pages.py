#!/usr/bin/env python3
"""Build a Pages artifact; deployment analytics values never enter source files."""
import argparse
import html
import os
from pathlib import Path
import shutil
from urllib.parse import urlsplit
import uuid


def build(source, destination, script_url='', website_id='', require_analytics=False):
    source, destination = Path(source), Path(destination)
    if source.is_symlink() or not source.is_dir() or destination.exists():
        raise ValueError('Use a regular website directory and a new output directory.')
    if source.resolve() in destination.resolve().parents:
        raise ValueError('The deployment artifact must be outside its source directory.')
    snippet = ''
    if script_url or website_id or require_analytics:
        try:
            parsed = urlsplit(script_url)
            if (parsed.scheme != 'https' or not parsed.hostname or parsed.username
                    or parsed.password or parsed.fragment
                    or any(ord(c) < 33 or ord(c) == 127 for c in script_url)):
                raise ValueError()
            normalized_id = str(uuid.UUID(website_id))
        except (ValueError, AttributeError):
            raise ValueError('Valid deployment analytics configuration is required.') from None
        snippet = ('<script defer data-cod-deploy-analytics src="'
                   + html.escape(script_url, quote=True) + '" data-website-id="'
                   + normalized_id + '"></script>\n')
    for path in source.rglob('*'):
        if path.is_symlink():
            raise ValueError('Symbolic links are not permitted in the Pages artifact.')
    original = (source / 'index.html').read_text()
    if '</head>' not in original or 'data-cod-deploy-analytics' in original:
        raise ValueError('Expected an uninjected source page with a closing head element.')
    shutil.copytree(source, destination)
    if snippet:
        (destination / 'index.html').write_text(original.replace('</head>', snippet + '</head>', 1))
    return bool(snippet)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--source', required=True, type=Path)
    parser.add_argument('--out', required=True, type=Path)
    parser.add_argument('--require-analytics', action='store_true')
    args = parser.parse_args()
    try:
        enabled = build(args.source, args.out,
                        os.environ.get('PAGES_ANALYTICS_SCRIPT_SRC', ''),
                        os.environ.get('PAGES_ANALYTICS_WEBSITE_ID', ''),
                        args.require_analytics)
    except ValueError as error:
        raise SystemExit(str(error)) from None
    print('Pages artifact prepared; source unchanged; deployment analytics configured.'
          if enabled else 'Pages artifact prepared without deployment analytics.')


if __name__ == '__main__':
    main()
