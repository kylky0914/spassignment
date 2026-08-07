"""Reproduce the findings in docs/csv-findings.md. Assumes an empty database."""

import csv
import datetime
from collections import Counter

PARENT_OF = {'SUBSTATION': None, 'TRANSFORMER': 'SUBSTATION', 'LV_BOARD': 'SUBSTATION',
             'SWITCHBOARD': 'SUBSTATION', 'SWITCHBOARD_PANEL': 'SWITCHBOARD'}
STATUSES = {'IN_SERVICE', 'MAINTENANCE', 'OUT_OF_SERVICE'}
DATE_FORMATS = ('%d/%m/%y', '%Y-%m-%d')

rows = list(csv.DictReader(open('grid_assets.csv')))
by_id = {r['asset_id']: r for r in rows if r['asset_id'].strip()}
duplicated = {k for k, n in Counter(r['asset_id'] for r in rows).items() if n > 1 and k.strip()}


def parses_as_date(value):
    for fmt in DATE_FORMATS:
        try:
            datetime.datetime.strptime(value, fmt)
            return True
        except ValueError:
            continue
    return False


def row_defects(row):
    """Pass 1 — everything decidable from one row plus a lookup."""
    asset_id, parent_id = row['asset_id'], row['parent_asset_id']
    kind, status = row['asset_type'], row['operational_status']
    found = []

    if not asset_id.strip():
        found.append('asset_id required')
    elif asset_id in duplicated:
        found.append('asset_id not unique')
    if not row['asset_name'].strip():
        found.append('asset_name required')
    if kind not in PARENT_OF:
        found.append(f'unsupported asset_type {kind}')
    if status not in STATUSES:
        found.append(f'unsupported status {status}')
    if kind == 'SUBSTATION' and parent_id:
        found.append('substation cannot have a parent')
    if kind != 'SUBSTATION' and kind in PARENT_OF and not parent_id:
        found.append('non-substation requires a parent')

    if parent_id == asset_id and parent_id:
        found.append('cannot parent itself')
    elif parent_id and parent_id not in by_id:
        found.append(f'parent {parent_id} not present')
    elif parent_id and PARENT_OF.get(kind) and by_id[parent_id]['asset_type'] != PARENT_OF[kind]:
        found.append(f'parent is {by_id[parent_id]["asset_type"]}, needs {PARENT_OF[kind]}')

    try:
        if row['rating_kva'] and float(row['rating_kva']) < 0:
            found.append(f'negative rating_kva {row["rating_kva"]}')
    except ValueError:
        found.append(f'non-numeric rating_kva {row["rating_kva"]}')

    if row['commissioned_date'] and not parses_as_date(row['commissioned_date']):
        found.append(f'invalid date {row["commissioned_date"]}')

    return found


def resolves_to_root(asset_id, seen=frozenset()):
    """Pass 2 — walk the parent chain to a SUBSTATION."""
    if asset_id in seen:
        return 'cycle'
    row = by_id.get(asset_id)
    if row is None:
        return 'dangling parent'
    if row['asset_type'] == 'SUBSTATION':
        return None if not row['parent_asset_id'] else 'substation with a parent'
    if not row['parent_asset_id']:
        return 'chain ends without a substation'
    return resolves_to_root(row['parent_asset_id'], seen | {asset_id})


per_row, graph_only = [], []
for index, row in enumerate(rows):
    line = index + 2                       # 1-indexed, header is line 1
    defects = row_defects(row)
    if defects:
        per_row.append((line, row['asset_id'] or '(blank)', '; '.join(defects)))
        continue
    if row['asset_id'].strip() and (reason := resolves_to_root(row['asset_id'])):
        graph_only.append((line, row['asset_id'], reason))

print(f'{len(rows)} data rows')
print(f'{len(per_row)} fail a per-row field or edge check')
print(f'{len(graph_only)} fail ONLY the root-resolution rule')
print(f'{len(per_row) + len(graph_only)} invalid, '
      f'{len(rows) - len(per_row) - len(graph_only)} surviving\n')

for line, asset_id, why in per_row:
    print(f'  line {line:>3}  {asset_id:<16} {why}')
for line, asset_id, why in graph_only:
    print(f'  line {line:>3}  {asset_id:<16} {why}   <- graph pass only')
