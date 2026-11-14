"""Read-only, served-connection effective configuration (SO2a §3.2/§3.6).

Effective configuration is the product defaults overlaid by full user replacements from the served
sibling `config.db`, then the project's ID selection. The retired `roster.toml` is never a runtime
source here: only the version-0 automatic import and explicit import-roster read its content.
"""
import hashlib
import json
import os
import sqlite3
import tomllib

from anjirlib.core import config_codec, config_store, paths, roster, seat_names
from anjirlib.core.errors import AnjirError


def _project_selection(conn, project_id):
    """A gone, stale or invalid pointer contributes no selection. Identity owns writes."""
    if project_id is None:
        return {}
    try:
        row = conn.execute('SELECT file FROM projects WHERE project_id=?', (project_id,)).fetchone()
    except sqlite3.OperationalError:
        # Read-only pre-SO databases do not yet have the pointer table.
        return {}
    if row is None or row[0] is None:
        return {}
    try:
        with open(row[0], 'rb') as file:
            data = tomllib.load(file)
    except (OSError, tomllib.TOMLDecodeError):
        return {}
    if (set(data) - {'schema', 'id', 'name', 'seats', 'actors'}
            or type(data.get('schema')) is not int or data['schema'] != 1
            or not isinstance(data.get('id'), str)
            or not roster.ACTOR_ID_RE.fullmatch(data['id']) or data['id'] != project_id):
        return {}
    if 'name' in data and (not isinstance(data['name'], str) or len(data['name']) > 60):
        return {}
    for key in ('seats', 'actors'):
        if key in data and (not isinstance(data[key], list)
                            or any(not isinstance(value, str) for value in data[key])):
            return {}
    return data


def _merged(defaults, user):
    """The installation configuration: defaults overlaid by full user replacements by (kind,id).

    Per-kind order is the defaults order first (a user body replaces the default in place), then
    user-only entities in their stored ordinal order. Returns `(order, by_key, user_by_key)`.
    """
    order = {kind: [] for kind in config_codec.KINDS}
    by_key = {}
    user_by_key = {}
    for record in defaults['entities']:
        key = (record['kind'], record['id'])
        by_key[key] = record
        order[record['kind']].append(key)
    for record in user:
        key = (record['kind'], record['id'])
        if key not in by_key:
            order[record['kind']].append(key)
        by_key[key] = record
        user_by_key[key] = record
    return order, by_key, user_by_key


def _project_seats(defaults, user_records, statuses, actors):
    """ROSTER R4: the installation seats after the project-independent canonical projection.

    Stored seat keys are grouped by canonical id **before** overlay, selection and reference validation. The
    shipped order comes first; custom seats follow in stored order. Untouched imported legacy seats contribute
    nothing (the full shipped contract applies); explicit overrides coalesce when identical; differing
    explicit overrides never pick a winner and yield the complete shipped seat plus a structured conflict
    diagnostic. `reviewer` has no unambiguous alias: it is retained data only. Stored rows are never changed.

    Returns `(seats, sources, diagnostics, retained)`.
    """
    shipped = {r['id']: r['body'] for r in defaults['entities'] if r['kind'] == 'seat'}
    groups = {}
    retained = []
    for record in user_records:
        if record['kind'] != 'seat':
            continue
        status = statuses.get(record['id'], 'unknown')
        if seat_names.is_retired(record['id']):
            retained.append({'kind': 'seat', 'id': record['id'], 'status': status, 'base': record['base'],
                             'reason': 'retired', 'body': record['body']})
            continue
        groups.setdefault(seat_names.canonical(record['id']), []).append((record, status))
    seats, sources, diagnostics = {}, {}, []
    for canon in list(shipped) + [key for key in groups if key not in shipped]:
        outcome = config_codec.resolve_seat_group(canon, groups.get(canon, []), shipped.get(canon), actors)
        seats[canon] = outcome['body']
        sources[canon] = {'layer': outcome['layer'], 'base': outcome['base']}
        if outcome['conflict'] is not None:
            diagnostics.append({'kind': 'alias-conflict', 'seat': canon,
                                'sources': outcome['conflict']['sources'],
                                'detail': config_codec.conflict_text(outcome['conflict'])})
        conflicting = {item['id'] for item in (outcome['conflict'] or {}).get('sources', [])}
        for member, status in groups.get(canon, []):
            if member['id'] in outcome['retained'] or member['id'] in conflicting:
                retained.append({'kind': 'seat', 'id': member['id'], 'status': status,
                                 'base': member['base'],
                                 'reason': 'conflict' if member['id'] in conflicting else 'not-active',
                                 'body': member['body']})
    return seats, sources, diagnostics, retained


def _sources(seats, actors, team, user_by_key):
    """`{seat:{id:{layer,base}},actor:{...},setting:{...}}` for the displayed entities only."""
    def entry(kind, entity_id):
        user = user_by_key.get((kind, entity_id))
        return {'layer': 'user' if user is not None else 'default',
                'base': user['base'] if user is not None else None}

    out = {'seat': {}, 'actor': {}, 'setting': {}}
    for seat_id in seats:
        out['seat'][seat_id] = entry('seat', seat_id)
    for actor_id in actors:
        out['actor'][actor_id] = entry('actor', actor_id)
    if team is not None:
        out['setting']['team.name'] = entry('setting', 'team.name')
    return out


def effective_detail(conn, project_id):
    """`effective` plus `diagnostics` (structured alias-conflict diagnostics) and `retained` (stored seat rows
    that do not contribute to the projection, with their status and reason). Never raises a conflict."""
    return effective(conn, project_id, detail=True)


def effective(conn, project_id, detail=False):
    """The sole production configuration seam: defaults + full user replacements + project selection.

    Returns the six first-cut keys `{seats,actors,team,ignored,hash,roster_error}` unchanged, plus
    `sources` and `selection`. `roster_error` is null after config migration, including a skipped
    import. A connection without a main filename has no defaults, seats or actors. `effective` is a
    reader only: it never initializes the sibling store, including when handed a raw connection.
    Seats are keyed by their canonical id (ROSTER R2/R4). `detail=True` (see `effective_detail`) adds the
    structured conflict diagnostics and the retained originals.
    """
    result = {'seats': {}, 'actors': {}, 'team': None, 'ignored': [], 'roster_error': None,
              'sources': {'seat': {}, 'actor': {}, 'setting': {}}, 'selection': {},
              'diagnostics': [], 'retained': []}
    if paths.config_file(conn) is not None:
        defaults = config_codec.load_defaults()
        snapshot = config_store.read(conn)
        selection = _project_selection(conn, project_id)
        result['selection'] = selection
        order, by_key, user_by_key = _merged(defaults, snapshot['entities'])
        actors = {key[1]: by_key[key]['body'] for key in order['actor']}
        seats, seat_sources, diagnostics, retained = _project_seats(
            defaults, snapshot['entities'], snapshot['statuses'], actors)
        result['diagnostics'] = diagnostics
        result['retained'] = retained
        team = None
        for key in order['setting']:
            if key[1] == 'team.name':
                team = by_key[key]['body']['value']
        # Stored project selections may carry old seat spellings: resolve them at read time, per project,
        # without ever rewriting the selection file.
        selected_ids = (None if 'seats' not in selection
                        else {seat_names.canonical(value) for value in selection['seats']})
        for value in selection.get('seats', []):
            if seat_names.canonical(value) not in seats:
                result['ignored'].append({'kind': 'seat', 'id': value})
        for value in selection.get('actors', []):
            if value not in actors:
                result['ignored'].append({'kind': 'actor', 'id': value})
        selected_actors = {key: value for key, value in actors.items()
                           if value['model'] is not None
                           and ('actors' not in selection or key in selection['actors'])}
        selected_seats = {}
        for key, seat in seats.items():
            if selected_ids is not None and key not in selected_ids:
                continue
            ids = [actor for actor in seat['actors']
                   if actors[actor]['model'] is None or actor in selected_actors]
            selected_seats[key] = {**seat, 'actors': ids}
            for actor in ids:
                if actors[actor]['model'] is None:
                    selected_actors[actor] = actors[actor]
        result['seats'] = selected_seats
        result['actors'] = selected_actors
        result['team'] = team
        result['sources'] = _sources(selected_seats, selected_actors, team, user_by_key)
        for seat_id in selected_seats:
            result['sources']['seat'][seat_id] = seat_sources[seat_id]
    canonical = json.dumps({'seats': result['seats'], 'actors': result['actors']},
                           sort_keys=True, separators=(',', ':'), ensure_ascii=False)
    result['hash'] = hashlib.sha256(canonical.encode('utf-8')).hexdigest()[:16]
    if not detail:
        del result['diagnostics'], result['retained']
    return result


def show_data(conn, project_id):
    """The nine exact keys §3.5 fixes for `show`/`config_show`: effective values plus sources/selection."""
    result = effective_detail(conn, project_id)
    data = {'schema': 1, 'project_id': project_id, 'seats': result['seats'], 'actors': result['actors'],
            'team': result['team'], 'ignored': result['ignored'], 'hash': result['hash'],
            'sources': result['sources'], 'selection': result['selection']}
    # ROSTER R4: present only when there is something to report, so a clean installation keeps the nine keys.
    if result['diagnostics']:
        data['diagnostics'] = result['diagnostics']
    if result['retained']:
        data['retained'] = result['retained']
    return data


def display_nickname(seat, actors, seat_id, actor_id=None):
    """Display-only fallback; never materialize it into hashed configuration."""
    if seat['nickname'] is not None:
        return seat['nickname']
    if actor_id in actors:
        return actors[actor_id]['name']
    if seat['actors']:
        return actors[seat['actors'][0]]['name']
    return seat_id


# --------------------------------------------------------------------------- Task 8: doctor findings
def _finding(kind, project_id, seat_address, detail):
    """One §3.6 finding row: null fields where the finding does not apply (never a live probe)."""
    return {'kind': kind, 'project_id': project_id, 'seat_address': seat_address, 'detail': detail}


def _doctor_project_ids(conn):
    """Every project id the ledger or the configuration can name, for the pointer findings."""
    ids = set()
    for table in ('projects', 'occupancies', 'sessions'):
        try:
            for (project_id,) in conn.execute(f'SELECT DISTINCT project_id FROM {table}'
                                              ' WHERE project_id IS NOT NULL'):
                ids.add(project_id)
        except sqlite3.OperationalError:
            continue
    return ids


def _pointer_finding(conn, project_id):
    """A recorded selection pointer whose file is gone or invalid (§3.2/§3.6).

    Moved here from occupancy in Task 8: configuration owns project-selection/project-file pointers, while
    occupancy keeps its operational findings and the context pointer read model.
    """
    try:
        row = conn.execute('SELECT file FROM projects WHERE project_id=?', (project_id,)).fetchone()
    except sqlite3.OperationalError:
        return None
    if row is None or row[0] is None:
        return None
    if _project_selection(conn, project_id):
        return None
    return _finding('stale-pointer', project_id, None,
                    f'project pointer file is gone or invalid: {row[0]}')


def _override_findings(snapshot, defaults):
    """Override bases whose shipped default changed version or disappeared (§3.3/§3.6).

    Only the stored user base and the current shipped defaults are compared: no release history and no
    retired-file content is read.
    """
    version = defaults['version']
    default_ids = {(record['kind'], record['id']) for record in defaults['entities']}
    findings = []
    for record in snapshot['entities']:
        base = record['base']
        if base is None:
            continue
        kind, entity_id = record['kind'], record['id']
        lookup = entity_id
        if kind == 'seat':
            if seat_names.is_retired(entity_id):
                continue  # retained history only: no default to track
            # an old base id still refers to the renamed default (the stored id and base are not rewritten)
            lookup = seat_names.canonical(entity_id)
        if (kind, lookup) not in default_ids:
            findings.append(_finding(
                'default-dropped', None, None,
                f'{kind} {entity_id} overrides base {base}, but the shipped default no longer exists; '
                f'run `anjir config rm {kind} {entity_id}`'))
            continue
        _prefix, _separator, base_version = base.partition('@')
        if base_version != version:
            findings.append(_finding(
                'base-changed', None, None,
                f'{kind} {entity_id} was overridden at default version {base_version}; the shipped default '
                f'is now {version}; run `anjir config diff {kind} {entity_id}`, then '
                f'`anjir config acknowledge {kind} {entity_id}` to keep the override'))
    return findings


def _import_finding(snapshot):
    """The latest skipped roster import and the exact repair command (§3.4/§3.6)."""
    outcome = snapshot['import_outcome']
    if outcome is None or outcome['kind'] != 'roster_import_skipped':
        return None
    detail = outcome['detail'] or {}
    error = detail.get('error') or 'the source could not be read'
    return _finding('import-skipped', None, None,
                    f'roster import skipped: {error}; fix the source, then run `anjir config import-roster`')


def doctor_findings(conn):
    """§3.6: configuration findings, sorted, read-only, never printing and never probing a live session.

    Each finding is `{kind,project_id,seat_address,detail}` with null where the field does not apply; the
    list is sorted by kind/project/address/detail with empty strings for the null sort. Configuration owns
    the skipped import and its repair command, the present retired roster (**stat only**, never its
    content), changed/dropped override bases, the project ignored IDs and stale/invalid project pointers,
    and a bootstrap parse/path problem. With an explicit served connection a bootstrap problem is a
    finding and the connection's sibling is still used; there is no fallback to another database.
    """
    findings = []
    try:
        paths.read_bootstrap(env=os.environ)
    except AnjirError as error:
        findings.append(_finding('bootstrap', None, None, str(error)))
    config_path = paths.config_file(conn)
    if config_path is not None:
        snapshot = config_store.read(conn)
        defaults = config_codec.load_defaults()
        skipped = _import_finding(snapshot)
        if skipped is not None:
            findings.append(skipped)
        findings += _override_findings(snapshot, defaults)
        for diagnostic in effective_detail(conn, None)['diagnostics']:
            findings.append(_finding('alias-conflict', None, None,
                                     diagnostic['detail'] + '; run `anjir config export DIR`, keep one body, '
                                     'then `anjir config import DIR --replace`'))
        retired = os.path.join(os.path.dirname(config_path), 'roster.toml')
        if os.path.exists(retired):  # stat only: after version 1 the file's content is never a source
            findings.append(_finding(
                'retired-roster', None, None,
                f'retired roster file is still present: {retired}; anjir does not read it; '
                'run `anjir config show` to inspect the effective configuration'))
        for project_id in sorted(_doctor_project_ids(conn)):
            for ignored in effective(conn, project_id)['ignored']:
                findings.append(_finding(
                    'unknown-selection', project_id, None,
                    f"{ignored['kind']} {ignored['id']} is not in the effective configuration; "
                    'run `anjir config show`'))
            pointer = _pointer_finding(conn, project_id)
            if pointer is not None:
                findings.append(pointer)
    return sorted(findings, key=lambda finding: (finding['kind'] or '', finding['project_id'] or '',
                                                 finding['seat_address'] or '', finding['detail'] or ''))


# --------------------------------------------------------------------------- Task 6: explicit edits
def _require_terminal():
    """SO2a §3.5/R8: every explicit config write checks terminal authority before parsing or readiness."""
    from anjirlib.core import protocol  # call-time: keep the core import graph acyclic
    if not protocol.by_user_allowed():
        raise AnjirError("config writes need the user's terminal (AD8)", 2)


def _user_layer(conn):
    """`(snapshot, shipped defaults)`: the one snapshot read of the explicit-edit and diff helpers."""
    return config_store.read(conn), config_codec.load_defaults()


def diff_data(conn, kind, entity_id):
    """Exact `{kind,id,base,default,user}`: the default and user bodies (None when absent) and the stored
    user base. `kind`/`id` must be a user override of a current default. A read, so no terminal authority."""
    snapshot, defaults = _user_layer(conn)
    user, statuses = snapshot['entities'], snapshot['statuses']
    user_row = next((record for record in user if record['kind'] == kind and record['id'] == entity_id), None)
    canon = _operand(user, kind, entity_id)
    default_row = next((record for record in defaults['entities']
                        if record['kind'] == kind and record['id'] == canon), None)
    if user_row is None and kind == 'seat':
        # the logical override of a renamed seat: the explicit rows stored under any spelling of it
        rows = _logical_override_rows(user, statuses, canon)
        if len({config_codec.canonical_json(row['body']) for row in rows}) > 1:
            raise AnjirError(f"seat {canon} has differing overrides stored as "
                             f"{', '.join(row['id'] for row in rows)}; diff one by its stored id", 2)
        user_row = rows[0] if rows else None
    if user_row is None or default_row is None:
        raise AnjirError(f"{kind} {entity_id} is not an override of a current default", 2)
    return {'kind': kind, 'id': canon, 'base': user_row['base'],
            'default': default_row['body'], 'user': user_row['body']}


def export_records(snapshot):
    """The portable records of a normal `config export` (ROSTER R4): one logical override per renamed seat.

    Rows that contribute nothing to the runtime projection (untouched imports and superseded originals of a
    shipped seat) are retained data: they stay in config.db and in `show` (`retained`), and are not exported,
    so a reimport can never turn them into duplicate active overrides. Explicit rows that coalesce are emitted
    once, under the canonical id (and canonical base) unless that would orphan a legacy actor owned by the old
    spelling. Differing explicit rows keep their stored ids so the user can repair them. Legacy actors are
    exported only while an emitted seat needs them.
    """
    defaults = config_codec.load_defaults()
    shipped = {r['id']: r['body'] for r in defaults['entities'] if r['kind'] == 'seat'}
    actors = {r['id']: r['body'] for r in defaults['entities'] if r['kind'] == 'actor'}
    actors.update({r['id']: r['body'] for r in snapshot['entities'] if r['kind'] == 'actor'})
    statuses = snapshot['statuses']
    seats = [r for r in snapshot['entities'] if r['kind'] == 'seat']
    dropped = {r['id'] for r in seats if seat_names.canonical(r['id']) in shipped
               and statuses.get(r['id'], 'unknown') in ('imported', 'superseded')}
    by_canon = {}
    for record in seats:
        if record['id'] not in dropped:
            by_canon.setdefault(seat_names.canonical(record['id']), []).append(record)
    emitted = {}
    for canon, rows in by_canon.items():
        distinct = {config_codec.canonical_json(config_codec.complete_seat(r['body'], shipped.get(canon), actors))
                    for r in rows}
        if canon not in shipped or len(distinct) != 1:
            emitted.update({r['id']: dict(r) for r in rows})
            continue
        pick = next((r for r in rows if r['id'] == canon), rows[0])
        record = dict(pick)
        owned = {a for a in pick['body']['actors']
                 if any(x['kind'] == 'actor' and x['id'] == a and x.get('legacy_seat') == pick['id']
                        for x in snapshot['entities'])}
        if pick['id'] != canon and not owned:
            record['id'] = canon
            if record['base'] is not None:
                record['base'] = canon + '@' + record['base'].partition('@')[2]
        emitted[pick['id']] = record
    out = []
    for record in snapshot['entities']:
        if record['kind'] == 'seat':
            if record['id'] in emitted:
                out.append(emitted[record['id']])
        elif record['kind'] == 'actor' and record.get('legacy_seat'):
            referenced = any(record['id'] in e['body']['actors'] for e in emitted.values())
            if referenced or record['legacy_seat'] in emitted:
                out.append(record)
        else:
            out.append(record)
    emitted_ids = {r['id'] for r in out if r['kind'] == 'seat'}
    # a legacy actor needs its owner seat in the same directory
    for record in list(out):
        if record['kind'] == 'actor' and record.get('legacy_seat') and record['legacy_seat'] not in emitted_ids:
            owner = next(r for r in seats if r['id'] == record['legacy_seat'])
            out.insert(0, dict(owner))
            emitted_ids.add(owner['id'])
    out.sort(key=lambda r: config_codec.KINDS.index(r['kind']))  # stable: per-kind relative order is kept
    return [{key: r[key] for key in ('kind', 'id', 'body', 'base', 'legacy_seat')} for r in out]


def _operand(user, kind, entity_id):
    """The canonical id an explicit seat operand addresses. A stored row's own spelling is stored-name
    resolution (silent, permanent); any other old spelling is explicit input (notice, or exit 2 after the
    PI-N1 switch) and the retired `reviewer` is refused with its three replacements."""
    if kind != 'seat' or any(r['kind'] == 'seat' and r['id'] == entity_id for r in user):
        return seat_names.canonical(entity_id) if kind == 'seat' else entity_id
    return seat_names.resolve_operand(entity_id)


def _logical_override_rows(user, statuses, canon):
    """The stored seat rows that make up the active override of canonical seat `canon` (explicit status)."""
    return [record for record in user if record['kind'] == 'seat' and not seat_names.is_retired(record['id'])
            and seat_names.canonical(record['id']) == canon
            and statuses.get(record['id'], 'unknown') in config_codec.EXPLICIT]


def _removal_targets(conn, kind, entity_id):
    """`(stored ids to delete, canonical default id)`: an exact stored row, else the logical override of a
    renamed seat addressed by any spelling (its explicit rows; untouched imports and superseded originals
    stay as retained data)."""
    if kind != 'seat':
        return [entity_id], entity_id
    snapshot, _defaults = _user_layer(conn)
    canon = _operand(snapshot['entities'], kind, entity_id)
    if any(record['kind'] == 'seat' and record['id'] == entity_id for record in snapshot['entities']):
        return [entity_id], canon
    rows = _logical_override_rows(snapshot['entities'], snapshot['statuses'], canon)
    return ([row['id'] for row in rows] or [entity_id]), canon


def remove(conn, kind, entity_id):
    """Delete one user row, revealing a default if any; no override refuses. Returns the affected IDs."""
    _require_terminal()
    ids, _canon = _removal_targets(conn, kind, entity_id)
    return config_store.apply_remove(conn, kind, entity_id, event='config_rm', ids=ids,
                                     detail={'kind': kind, 'id': entity_id})


def reset(conn, kind, entity_id):
    """Delete the user override of a current default, revealing the shipped default."""
    _require_terminal()
    ids, canon = _removal_targets(conn, kind, entity_id)
    return config_store.apply_remove(conn, kind, entity_id, event='config_reset', require_default=True,
                                     ids=ids, default_id=canon, detail={'kind': kind, 'id': entity_id})


def acknowledge(conn, kind, entity_id):
    """ROSTER R8: terminal-only. Record that the user saw the current shipped default version of one overridden
    entity, so doctor's `base-changed` stops for it until the next shipped version.

    The addressed entity is the logical override: for a seat, every stored row under any spelling of its
    canonical id (the stored ids and bases are not rewritten; each row's base keeps its own id prefix and moves
    to the current version). Only that entity's `base` changes: no override body, actor, provenance or edited
    status, no other entity and no global reset. A repeat is harmless. A missing entity, a shipped default with
    no user override, a dropped default and the retired `reviewer` refuse before any write; `diff` and doctor
    stay read-only and are never an acknowledgment."""
    _require_terminal()
    if kind not in config_codec.KINDS:
        raise AnjirError(f"unknown kind {kind}", 2)

    def select(existing, defaults):
        canon = _operand(existing, kind, entity_id)
        rows = [record for record in existing if record['kind'] == kind
                and (seat_names.canonical(record['id']) == canon and not seat_names.is_retired(record['id'])
                     if kind == 'seat' else record['id'] == entity_id)]
        if not rows or not any(record['kind'] == kind and record['id'] == canon for record in defaults['entities']):
            raise AnjirError(f"{kind} {entity_id} is not an override of a current default", 2)
        return canon, rows, defaults['version']
    return config_store.apply_acknowledge(conn, kind, entity_id, select=select)


def import_dir(conn, path, *, replace=False):
    """Validate a portable directory, then upsert (or replace with) its user layer atomically."""
    _require_terminal()
    entities = config_codec.load_dir(path)
    return config_store.apply(conn, entities, replace=replace, event='config_import',
                              detail={'path': path, 'replace': bool(replace)})


def import_roster(conn, path=None, *, force=False):
    """Explicitly convert and import a first-cut roster file; the default source is the served sibling.

    Without `--force`, any successful `roster_imported` event refuses. A missing explicit/default source
    exits 2 with no event. The source bytes are read once and never written or deleted.
    """
    _require_terminal()
    if path is None:
        config_path = paths.config_file(conn)
        if config_path is None:
            raise AnjirError("configuration edits need a file-backed served state (config.db)", 2)
        path = os.path.join(os.path.dirname(config_path), 'roster.toml')
    try:
        with open(path, 'rb') as handle:
            raw = handle.read()
    except OSError as error:
        raise AnjirError(f"roster source {path}: {error}", 2)
    sha256 = hashlib.sha256(raw).hexdigest()
    try:
        data = tomllib.loads(raw.decode('utf-8'))
        parsed = roster._configuration_from_data(path, data)
    except (tomllib.TOMLDecodeError, UnicodeDecodeError, roster.RosterError) as error:
        raise AnjirError(f"roster source {path}: {error}", 2)
    defaults = config_codec.load_defaults()
    entities = config_store._records_from_parsed(parsed, layer='roster', defaults=defaults)
    return config_store.apply_roster(conn, path, entities, force=force, sha256=sha256)
