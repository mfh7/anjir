"""SO effective configuration contract (AC1–AC5), converted for the SO2a runtime cutover.

Effective configuration now overlays the shipped defaults with the served sibling `config.db` user
layer; `roster.toml` is no longer a runtime source. This module tests the user layer and project
selection in isolation, so it pins an empty valid defaults object locally (never a runtime override)
and seeds the user rows through `support.seed_config`.
"""
import support
import hashlib
import json
import os
from pathlib import Path
import sqlite3
import time
import tempfile
import unittest
from unittest import mock

from anjirlib.core import config, config_codec, db, roster, sessions, occupancy

ROSTER = '''[team]
name="Team"
[actors.alpha]
name="Alpha"
model="vendor/model-1"
persona="Careful"
[actors.bravo]
name="Bravo"
model="MODEL_2"
[seats.lead]
position="Manager"
actors=["bravo", "alpha"]
expertise=["planning", "review"]
profile="Brief"
[seats.Legacy.PM]
'''
# A quoted legacy id is deliberately outside the explicit actor grammar.
ROSTER = ROSTER.rsplit('[seats.Legacy.PM]', 1)[0] + '''[seats."Legacy.PM"]
nickname="Legacy"
position="Old role"
character="Old persona"
[seats.empty]
position="Vacant"
actors=[]
'''

_REAL_LOAD_DEFAULTS = config_codec.load_defaults


class TestConfig(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.path = self.root / 'roster.toml'
        # The user-layer/selection contract is tested in isolation: pin an empty valid defaults object
        # locally. The shipped defaults themselves are checked in test_c05's defaults assertions.
        patcher = support.empty_defaults()
        patcher.start()
        self.addCleanup(patcher.stop)
        self.conn = db.connect(str(self.root / 'state.db'))
        self.addCleanup(self.conn.close)
        self.path.write_text(ROSTER)
        support.seed_config(self.conn, ROSTER)

    def effective(self, project=None):
        return config.effective(self.conn, project)

    def reseed(self, text):
        """Replace the served user layer (a deliberate contract replacement for a roster file edit)."""
        support.seed_config(self.conn, text)

    def pointer(self, text, filename='project.toml'):
        path = self.root / filename
        path.write_text(text)
        self.conn.execute('INSERT OR REPLACE INTO projects VALUES (?, ?, ?, ?)',
                          ('proj', str(path), 123.0, None))
        return path

    def test_c01_served_path(self):
        other = self.root / 'other'
        other.mkdir()
        (other / 'roster.toml').write_text('[seats.other]\nnickname="Other"\nposition="Other"\n')
        original = self.path.read_bytes()
        with mock.patch.dict(os.environ, {'ANJIR_DB': str(other / 'state.db')}):
            # effective follows the served connection's sibling config.db, not ambient ANJIR_DB
            self.assertEqual(set(self.effective()['seats']), {'lead', 'Legacy.PM', 'empty'})
            self.assertEqual(roster._served_db_filename(self.conn), str((self.root / 'state.db').resolve()))
            memory = sqlite3.connect(':memory:')
            try:
                self.assertEqual(config.effective(memory, None)['seats'], {})
                self.assertEqual(config.effective(memory, None)['actors'], {})
                self.assertEqual(set(config.effective(memory, None)),
                                 {'seats', 'actors', 'team', 'ignored', 'hash', 'roster_error',
                                  'sources', 'selection'})
            finally:
                memory.close()
        self.assertEqual(self.effective()['team'], 'Team')
        with mock.patch.dict(os.environ, {'ANJIR_DB': str(self.root / 'state.db')}):
            self.assertEqual(roster.roster_path(), str(self.root / 'roster.toml'))
            # the first-cut parser predates the ROSTER R6 metadata; compare the legacy seat fields only
            legacy_fields = {name: {key: value for key, value in seat.items()
                                    if key not in ('division', 'reports_to', 'allowed_models')}
                             for name, seat in self.effective()['seats'].items()}
            self.assertEqual(roster.load_roster(), legacy_fields)
        fake = mock.Mock()
        fake.execute.return_value = []
        self.assertEqual(roster._served_db_filename(fake), '')
        self.assertEqual(self.path.read_bytes(), original)
        # §3.4: after version 1 the retired roster is never a runtime source. Deleting or corrupting it
        # never changes effective configuration and never surfaces a roster_error.
        self.path.unlink()
        result = self.effective()
        self.assertEqual(set(result['seats']), {'lead', 'Legacy.PM', 'empty'})
        self.assertEqual(result['team'], 'Team')
        self.assertIsNone(result['roster_error'])
        self.path.write_text('invalid [[[ TOML')
        self.assertEqual(set(self.effective()['seats']), {'lead', 'Legacy.PM', 'empty'})
        self.assertIsNone(self.effective()['roster_error'])
        with mock.patch.object(roster, '_read_roster_file', side_effect=PermissionError('denied')):
            self.assertEqual(set(self.effective()['seats']), {'lead', 'Legacy.PM', 'empty'})
        self.path.write_text(ROSTER)

    def test_c02_selection(self):
        self.pointer('schema=1\nid="proj"\nseats=["lead", "Legacy.PM", "empty", "ghost"]\nactors=["alpha", "missing"]\n')
        result = self.effective('proj')
        self.assertEqual(result['seats']['lead']['actors'], ['alpha'])
        self.assertEqual(result['seats']['Legacy.PM']['actors'], ['Legacy.PM'])
        self.assertEqual(result['seats']['empty']['actors'], [])
        self.assertEqual(set(result['actors']), {'alpha', 'Legacy.PM'})
        self.assertEqual(result['ignored'], [{'kind': 'seat', 'id': 'ghost'}, {'kind': 'actor', 'id': 'missing'}])
        self.pointer('schema=1\nid="proj"\nactors=["alpha", "bravo"]\n')
        self.assertEqual(self.effective('proj')['seats']['lead']['actors'], ['bravo', 'alpha'])
        self.pointer('schema=1\nid="proj"\nactors=[]\n')
        self.assertEqual(self.effective('proj')['seats']['lead']['actors'], [])
        self.assertEqual(set(self.effective('proj')['actors']), {'Legacy.PM'})
        self.pointer('schema=1\nid="proj"\nseats=[]\n')
        self.assertEqual(self.effective('proj')['seats'], {})
        self.assertEqual(set(self.effective('proj')['actors']), {'alpha', 'bravo'})
        for text in ['schema=1\nid="other"\nseats=[]\n', 'schema=true\nid="proj"\n',
                     'schema=2\nid="proj"\n', 'schema=1\nid="proj"\nseats="lead"\n',
                     'schema=1\nid="proj"\nextra=1\n', 'invalid [[',
                     'schema=1\nid="proj"\nname=2\n',
                     'schema=1\nid=2\n', 'schema=1\nid="proj"\nseats=[1]\n',
                     'schema=1\nid="proj"\nactors="alpha"\n',
                     'schema=1\nid="proj"\nactors=[1]\n',
                     'schema=1\nid="proj"\nname="' + 'x'*61 + '"\n']:
            with self.subTest(text=text):
                # Give invalid metadata a visible selection, so accepting it is detected.
                self.pointer(text + ('seats=[]\n' if 'seats=' not in text else ''))
                self.assertEqual(self.effective('proj')['seats']['lead']['actors'], ['bravo', 'alpha'])
        for name in ['', 'N'*60]:
            self.pointer('schema=1\nid="proj"\nname=' + json.dumps(name) + '\nseats=[]\n')
            self.assertEqual(self.effective('proj')['seats'], {})
        self.conn.execute('INSERT INTO projects VALUES (?, ?, ?, ?)',
                          ('Bad.ID', str(self.root / 'bad.toml'), 0, None))
        (self.root / 'bad.toml').write_text('schema=1\nid="Bad.ID"\nseats=[]\n')
        self.assertIn('lead', self.effective('Bad.ID')['seats'])
        latest = self.pointer('schema=1\nid="proj"\nseats=["empty"]\n', 'latest.toml')
        self.assertEqual(set(self.effective('proj')['seats']), {'empty'})
        latest.unlink()
        self.assertIn('lead', self.effective('proj')['seats'])
        self.assertIn('lead', self.effective(None)['seats'])
        self.conn.execute('UPDATE projects SET file=NULL WHERE project_id="proj"')
        self.assertIn('lead', self.effective('proj')['seats'])

    def test_c03_hash(self):
        result = self.effective()
        canonical = json.dumps({'seats': result['seats'], 'actors': result['actors']},
                               sort_keys=True, separators=(',', ':'), ensure_ascii=False)
        expected = hashlib.sha256(canonical.encode('utf-8')).hexdigest()[:16]
        self.assertEqual(result['hash'], expected)
        self.assertEqual(len(result['hash']), 16)
        # A team-only change is not hashed; a value/list change is. Deliberate contract replacement: the
        # change is a served-store reseed, not a roster file edit.
        for replacement in [ROSTER.replace('name="Team"', 'name="Else"')]:
            self.reseed(replacement)
            self.assertEqual(self.effective()['hash'], expected)
        for replacement in [ROSTER.replace('Manager', '管理者'), ROSTER.replace('Careful', 'Bold'),
                            ROSTER.replace('["bravo", "alpha"]', '["alpha", "bravo"]')]:
            self.reseed(replacement)
            changed = self.effective()
            encoded = json.dumps({'seats': changed['seats'], 'actors': changed['actors']},
                                 sort_keys=True, separators=(',', ':'), ensure_ascii=False).encode('utf-8')
            self.assertEqual(changed['hash'], hashlib.sha256(encoded).hexdigest()[:16])
            self.assertNotEqual(changed['hash'], expected)
        self.reseed(ROSTER)
        self.conn.execute('PRAGMA user_version=2')
        self.pointer('schema=1\nid="proj"\nactors=["alpha", "bravo", "unknown"]\n')
        self.assertEqual(self.effective('proj')['hash'], expected)
        self.conn.execute('UPDATE projects SET seen_at=999')
        self.assertEqual(self.effective('proj')['hash'], expected)
        config.display_nickname(result['seats']['lead'], result['actors'], 'lead', 'alpha')
        self.assertEqual(self.effective()['hash'], expected)

    def test_c04_roster_schema(self):
        # The pure first-cut parser remains strict and is exercised directly on the retired file.
        parsed = roster.load_roster(str(self.path))
        self.assertEqual(parsed['empty']['actors'], [])
        self.assertEqual(parsed['Legacy.PM']['actors'], ['Legacy.PM'])
        self.assertIsNone(self.effective()['actors']['Legacy.PM']['model'])
        self.assertEqual(self.effective()['actors']['bravo']['persona'], '')
        self.path.write_text('unrelated=42\n' + ROSTER)
        self.assertEqual(roster.load_roster(str(self.path)), parsed)
        # parsed-value changes are served-store reseeds, not runtime file edits
        self.reseed('[seats.lead]\nnickname="N"\nposition="P"\n')
        self.assertEqual(self.effective()['actors']['lead']['persona'], '')
        self.reseed('[actors.aa]\nname="' + 'x'*60 + '"\nmodel="m"\n')
        self.assertEqual(self.effective()['actors']['aa']['name'], 'x'*60)
        for name in ['  Trimmed  ', 'x'*40]:
            self.reseed('[team]\nname=' + json.dumps(name) + '\n')
            self.assertEqual(self.effective()['team'], name.strip())
        cases = [
            ('team="bad"\n', 'team'),
            ('[team]\nextra="bad"\nname="T"\n', 'extra'),
            ('[team]\nname=3\n', 'name'),
            ('[team]\nname=""\n', 'name'),
            ('[team]\nname="  "\n', 'name'),
            ('[team]\nname="bad\\nname"\n', 'name'),
            ('[team]\nname="' + 'x'*41 + '"\n', 'name'),
            ('[actors.X]\nname="X"\nmodel="m"\n', 'X'),
            ('[actors.a]\nname="X"\nmodel="m"\n', 'a'),
            ('[actors.aa]\nmodel="m"\n', 'name'),
            ('[actors.aa]\nname=""\nmodel="m"\n', 'name'),
            ('[actors.aa]\nname=2\nmodel="m"\n', 'name'),
            ('[actors.aa]\nname="bad\\nname"\nmodel="m"\n', 'name'),
            ('[actors.aa]\nname="' + 'x'*61 + '"\nmodel="m"\n', 'name'),
            ('[actors.aa]\nname="A"\n', 'model'),
            ('[actors.aa]\nname="A"\nmodel=3\n', 'model'),
            ('[actors.aa]\nname="A"\nmodel="AuTo"\n', 'model'),
            ('[actors.aa]\nname="A"\nmodel="bad model"\n', 'model'),
            ('[actors.aa]\nname="A"\nmodel="' + 'x'*101 + '"\n', 'model'),
            ('[actors.aa]\nname="A"\nmodel="m"\npersona=[]\n', 'persona'),
            ('[actors.aa]\nname="A"\nmodel="m"\nexpertise=[]\n', 'expertise'),
            ('actors=[]\n', 'actors'), ('[actors]\naa=1\n', 'aa'),
            ('seats=[]\n', 'seats'), ('[seats]\nlead=1\n', 'lead'),
            ('[seats."bad name"]\nnickname="N"\nposition="P"\n', 'seat name'),
            ('[seats.lead]\nposition="P"\n', 'nickname'),
            ('[seats.lead]\nnickname="N"\n', 'position'),
            ('[seats.lead]\nnickname="N"\nposition=""\n', 'position'),
            ('[seats.lead]\nnickname="N"\nposition=2\n', 'position'),
            ('[seats.lead]\nposition="P"\nactors=[]\nnickname=""\n', 'nickname'),
            ('[seats.lead]\nposition="P"\nactors="aa"\n', 'actors'),
            ('[seats.lead]\nposition="P"\nactors=""\n', 'actors'),
            ('[seats.lead]\nposition="P"\nactors=[1]\n', 'actors'),
            ('[seats.lead]\nposition="P"\nactors=["unknown"]\n', 'actors'),
            ('[seats.lead]\nposition="P"\nactors=[]\nexpertise="one"\n', 'expertise'),
            ('[seats.lead]\nposition="P"\nactors=[]\nexpertise=[1]\n', 'expertise'),
        ]
        for key in ['duties', 'profile', 'character']:
            cases.append((f'[seats.lead]\nnickname="N"\nposition="P"\n{key}=2\n', key))
        cases.extend([(ROSTER.replace('["bravo", "alpha"]', '["alpha", "alpha"]'), 'actors'),
                      (ROSTER.replace('profile="Brief"', 'bogus="x"'), 'bogus'),
                      ('[actors.lead]\nname="A"\nmodel="m"\n[seats.lead]\nnickname="N"\nposition="P"\n', 'lead')])
        before = set(self.effective()['seats'])
        for text, field in cases:
            with self.subTest(field=field, text=text):
                self.path.write_text(text)
                with self.assertRaises(roster.RosterError) as caught:
                    roster.load_roster(str(self.path))
                self.assertEqual(caught.exception.code, 2)
                self.assertIn(field, str(caught.exception))
                self.assertIn(str(self.path), str(caught.exception))
                # an invalid runtime file is never a source: effective is unchanged and has no error
                result = self.effective()
                self.assertEqual(set(result['seats']), before)
                self.assertIsNone(result['roster_error'])
        self.reseed(ROSTER)
        # the parser compatibility helper still validates the retired file directly
        self.path.write_text('invalid [[[ TOML')
        with mock.patch.dict(os.environ, {'ANJIR_DB': str(self.root / 'state.db')}):
            seats, warning = roster._roster_or_warn()
            self.assertEqual(seats, {})
            self.assertIn('roster.toml invalid', warning)
            self.assertIn(str(self.path), warning)
            self.assertIn('showing plain names', warning)
            self.path.write_text(ROSTER.replace('name="Team"', 'name=2'))
            seats, warning = roster._roster_or_warn()
            self.assertIn('lead', seats)
            self.assertIsNone(warning)
        self.path.write_text('invalid [[[ TOML')
        self.conn.execute('INSERT INTO sessions(name,harness,native_id) VALUES ("lead","claude","test")')
        # effective no longer surfaces a roster_error, so whoami resolves the seeded seat
        who = roster.whoami_data(self.conn, {'principal': 'session', 'harness': 'claude', 'native_id': 'test'})
        self.assertEqual(who['name'], 'lead')
        # The seat-string diagnostic names the entity, the field and the rule it violated.
        for text, expected in (
            ('[seats.lead]\nnickname="N"\nposition=""\n', 'seats.lead.position must be a non-empty string'),
            ('[seats.lead]\nposition="P"\nactors=[]\nnickname=""\n', 'seats.lead.nickname must be a non-empty string'),
            ('[seats.lead]\nnickname="N"\nposition="P"\nduties=2\n', 'seats.lead.duties must be a string'),
            ('[seats.lead]\nnickname="N"\nposition="P"\ncharacter=2\n', 'seats.lead.character must be a string'),
        ):
            self.path.write_text(text)
            with self.assertRaises(roster.RosterError) as caught:
                roster.load_roster(str(self.path))
            self.assertIn(expected, str(caught.exception))
        # A non-table payload is refused naming the path and the rule, at both parser entry points.
        self.assertIsNone(roster._team_from_data(str(self.path), None))
        for bad in (None, [1], "seats"):
            with self.assertRaises(roster.RosterError) as caught:
                roster._configuration_from_data(str(self.path), bad)
            self.assertIn("roster must be a table", str(caught.exception))
            self.assertIn(str(self.path), str(caught.exception))
        # C2: the file-reading compatibility wrapper applies the same rule to the file it is given, names
        # that path in a diagnostic, and reads the served sibling roster only when no path is supplied.
        self.path.write_text(ROSTER)
        other = self.root / 'other-roster.toml'
        other.write_text('[team]\nname="Wrapper Team"\n')
        self.assertEqual(roster.team_name(str(other)), 'Wrapper Team')
        with mock.patch.dict(os.environ, {'ANJIR_DB': str(self.root / 'state.db')}):
            self.assertEqual(roster.team_name(), 'Team')
            self.assertEqual(roster.team_name(), roster.team_name(str(self.path)))
        other.write_text('[team]\nname=""\n')
        with self.assertRaises(roster.RosterError) as caught:
            roster.team_name(str(other))
        self.assertIn(str(other), str(caught.exception))
        self.assertIn('team.name must be a non-empty string', str(caught.exception))

    def test_c05_display_expertise(self):
        import inspect
        self.assertEqual(list(inspect.signature(roster._occupancy_actor).parameters),
                         ["conn", "occupancy_id", "actors"])  # FIX-1 N2: no dead project parameter.
        result = self.effective()
        seats, actors = result['seats'], result['actors']
        self.assertEqual(config.display_nickname(seats['lead'], actors, 'lead', 'alpha'), 'Alpha')
        self.assertEqual(config.display_nickname(seats['lead'], actors, 'lead'), 'Bravo')
        self.assertEqual(config.display_nickname(seats['empty'], actors, 'empty'), 'empty')
        self.assertEqual(config.display_nickname(seats['Legacy.PM'], actors, 'Legacy.PM', 'alpha'), 'Legacy')
        self.assertEqual(seats['lead']['expertise'], ['planning', 'review'])
        self.assertEqual(seats['lead']['profile'], 'Brief')
        self.assertEqual(actors['alpha']['persona'], 'Careful')
        self.assertEqual(actors['Legacy.PM']['persona'], 'Old persona')
        self.assertEqual(actors['Legacy.PM']['name'], 'Legacy')
        self.assertEqual(seats['Legacy.PM']['character'], 'Old persona')
        self.assertIsNone(seats['lead']['duties'])
        self.assertIsNone(seats['lead']['character'])
        self.reseed(ROSTER.replace('profile="Brief"', 'duties="Lead"\nprofile="Brief"'))
        self.assertEqual(self.effective()['seats']['lead']['duties'], 'Lead')
        self.conn.execute('INSERT INTO sessions(name,harness,native_id,last_model,project_id) VALUES ("claude-pm","claude","test","MODEL_2","proj")')
        # SO §3.12: the project selection scopes the effective seats/actors, a non-first occupancy actor
        # exercises the display fallback, and a nonzero run count exercises `runs`.
        self.pointer('schema=1\nid="proj"\nseats=["lead", "Legacy.PM"]\nactors=["bravo", "alpha"]\n')
        self.conn.execute("INSERT INTO occupancies(id,seat,project_id,actor,harness,native_id,model,state,"
                          "started_at,started_by) VALUES('o-pm','lead','proj','alpha','claude','test','MODEL_2',"
                          "'active',1,'test')")
        self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                          "started_at,ended_at,seat_address) VALUES('r-1','so','develop','lead','m','proj','c',"
                          "'/w','/w/l',?,NULL,'lead@proj')", (time.time(),))
        data = roster.roster_data(self.conn, 'proj')
        # the seat selection is applied: the installation-only `empty` seat is absent
        self.assertEqual([s['name'] for s in data['seats']], ['lead', 'Legacy.PM'])
        self.assertEqual(data, {'team': 'Team', 'seats': [
            {'name': 'lead', 'nickname': 'Alpha', 'position': 'Manager', 'character': None,
             'duties': 'Lead', 'profile': 'Brief', 'actors': ['bravo', 'alpha'],
             'expertise': ['planning', 'review'],
             # ROSTER R6: a custom seat has no division/reporting seat; its allow-list is derived from the
             # concrete models of its actors (a null-model legacy actor grants none)
             'division': None, 'reports_to': None, 'allowed_models': ['MODEL_2', 'vendor/model-1'],
             'occupant': {'harness': 'claude', 'last_model': 'MODEL_2',
                          'actor': {'id': 'alpha', 'name': 'Alpha'}, 'occupancy': 'o-pm'}, 'runs': 1},
            {'name': 'Legacy.PM', 'nickname': 'Legacy', 'position': 'Old role', 'character': 'Old persona',
             'duties': None, 'profile': None, 'actors': ['Legacy.PM'], 'expertise': [],
             'division': None, 'reports_to': None, 'allowed_models': [],
             'occupant': None, 'runs': 0}]})
        # §3.12 occupant/actor lookups: a missing occupancy row and an actor id no longer in the map
        self.assertIsNone(roster._occupancy_actor(self.conn, 'o-missing', {}))
        self.conn.execute("INSERT INTO occupancies(id,seat,project_id,actor,harness,native_id,model,state,"
                          "started_at,started_by) VALUES('o-ghost','lead','proj','ghost','claude','ghost',NULL,"
                          "'active',1,'test')")
        self.assertEqual(roster._occupancy_actor(self.conn, 'o-ghost', {}),
                         {'id': 'ghost', 'name': 'ghost'})
        # §3.12 whoami seat: the full wire shape, the handle name, and the non-first occupancy actor
        identity = {'principal': 'session', 'harness': 'claude', 'native_id': 'test'}
        who = roster.whoami_data(self.conn, identity)
        self.assertEqual(set(who), {'principal', 'name', 'harness', 'last_model', 'seat'})
        self.assertEqual((who['principal'], who['harness'], who['last_model']),
                         ('session', 'claude', 'MODEL_2'))
        self.assertEqual(who['name'], 'claude-pm')
        self.assertEqual(who['seat'], {'name': 'lead', 'nickname': 'Alpha', 'position': 'Manager',
                                       'character': None, 'duties': 'Lead', 'profile': 'Brief',
                                       'actors': ['bravo', 'alpha'], 'expertise': ['planning', 'review'],
                                       'division': None, 'reports_to': None,
                                       'allowed_models': ['MODEL_2', 'vendor/model-1'],
                                       'address': 'lead@proj', 'project': 'proj',
                                       'actor': {'id': 'alpha', 'name': 'Alpha'}, 'occupancy': 'o-pm'})
        # a seat with an empty effective actor list: no actor, nickname falls back to the seat id
        self.pointer('schema=1\nid="proj"\nseats=["lead", "Legacy.PM", "empty"]\nactors=["bravo", "alpha"]\n',
                     'empty.toml')
        self.conn.execute('INSERT INTO sessions(name,harness,native_id,last_model,project_id)'
                          ' VALUES ("claude-empty","claude","e2","m","proj")')
        self.conn.execute("INSERT INTO occupancies(id,seat,project_id,actor,harness,native_id,model,state,"
                          "started_at,started_by) VALUES('o-empty','empty','proj',NULL,'claude','e2',NULL,"
                          "'active',1,'test')")
        who_empty = roster.whoami_data(self.conn, {'principal': 'session', 'harness': 'claude',
                                                   'native_id': 'e2'})
        self.assertEqual((who_empty['seat']['name'], who_empty['seat']['nickname']),
                         ('empty', 'empty'))
        self.assertIsNone(who_empty['seat']['actor'])
        # a view with a seat but no occupancy is not a seat (the `or` guard, not `and`)
        self.assertIsNone(roster._whoami_seat(self.conn, {'occupancy': None, 'seat': 'lead',
                                                          'project_id': 'proj', 'name': 'x', 'handle': 'x'}))
        self.assertEqual(roster.whoami_data(self.conn, {'principal': 'user'}),
                         {'principal': 'user', 'name': None, 'harness': None, 'last_model': None, 'seat': None})
        for identity in [{'principal': 'session'}, {'principal': 'session', 'harness': 'codex', 'native_id': 'absent'}]:
            self.assertEqual(roster.whoami_data(self.conn, identity),
                             {'principal': 'session', 'name': None, 'harness': identity.get('harness'),
                              'last_model': None, 'seat': None})
        # a session whose active occupancy ends (or holds no effective seat) resolves no seat
        me = {'principal': 'session', 'harness': 'claude', 'native_id': 'test'}
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='test' WHERE id='o-pm'")
        self.assertIsNone(roster.whoami_data(self.conn, me)['seat'])
        self.assertEqual(roster.whoami_data(self.conn, me)['name'], 'claude-pm')  # name stays the handle

        # a project selection that removes a seat makes that seat's occupancy resolve no seat
        self.pointer('schema=1\nid="proj"\nseats=["Legacy.PM"]\nactors=["bravo", "alpha"]\n', 'narrow.toml')
        self.conn.execute("UPDATE occupancies SET state='active', ended_reason=NULL WHERE id='o-pm'")
        self.assertEqual([s['name'] for s in roster.roster_data(self.conn, 'proj')['seats']], ['Legacy.PM'])
        self.assertIsNone(roster.whoami_data(self.conn, me)['seat'])
        # restore the full user layer for the no-project checks below
        self.reseed(ROSTER)

        # A no-project caller sees the installation seats vacant with zero runs, and an installation seat
        # with no nickname and an empty actor list falls back to the seat id (never None).
        self.reseed('[seats.anon]\nposition="Anon"\nactors=[]\n')
        self.conn.execute("INSERT INTO occupancies(id,seat,project_id,actor,harness,native_id,model,state,"
                          "started_at,started_by) VALUES('o-anon','anon','proj',NULL,'claude','anon',NULL,"
                          "'active',1,'test')")
        self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                          "started_at,ended_at,seat_address) VALUES('r-noproj','so','develop','anon','m',NULL,"
                          "'c','/w','/w/l',?,NULL,'anon@None')", (time.time(),))
        no_proj = roster.roster_data(self.conn, None)
        anon = no_proj['seats'][0]
        self.assertEqual(anon['nickname'], 'anon')   # seat id fallback, never None
        self.assertIsNone(anon['occupant'])          # a caller without a project sees it vacant
        self.assertEqual(anon['runs'], 0)            # ... and zero runs: a no-project caller never counts

        # §3.12: an actor removed from the project's selection is still the occupancy's actor id, but its
        # display name falls back to the id (the project's effective actor map, not the installation one).
        self.reseed(ROSTER)
        self.pointer('schema=1\nid="proj"\nseats=["lead"]\nactors=["bravo"]\n', 'sel.toml')
        self.conn.execute("UPDATE occupancies SET state='active', ended_reason=NULL WHERE id='o-pm'")
        removed_actor = roster.roster_data(self.conn, 'proj')['seats'][0]['occupant']['actor']
        self.assertEqual(removed_actor, {'id': 'alpha', 'name': 'alpha'})

        # ROSTER R1/R5: the shipped defaults carry the 21 canonical seats with profiles, a concrete actor
        # list each, the ten shipped actors and no team. Read the real defaults explicitly, since this
        # module pins an empty defaults object for the user-layer contract.
        defaults = _REAL_LOAD_DEFAULTS()
        seats = [e for e in defaults['entities'] if e['kind'] == 'seat']
        self.assertEqual(len(seats), 21)
        self.assertEqual(seats[0]['id'], 'project-manager')
        self.assertTrue(all(len(e['body']['profile'] or '') > 200 for e in seats))
        self.assertTrue(any(e['body']['expertise'] for e in seats))
        self.assertTrue(all(e['body']['actors'] for e in seats))
        self.assertEqual(len([e for e in defaults['entities'] if e['kind'] == 'actor']), 10)
        self.assertFalse([e for e in defaults['entities'] if e['kind'] == 'setting'])
        # an explicit-actor fixture round-trips model/persona through the codec
        explicit = [
            {"kind": "seat", "id": "dev", "body": {"position": "Developer", "nickname": "Dev",
             "character": None, "duties": None, "profile": "P", "expertise": ["implementation"],
             "actors": ["dev-standard"]}, "base": None, "legacy_seat": None},
            {"kind": "actor", "id": "dev-standard", "body": {"name": "Dev Actor",
             "model": "example/model-1", "persona": "Careful"}, "base": None, "legacy_seat": None},
        ]
        normalized = config_codec.validate(explicit, layer="fixture")
        self.assertEqual(normalized[1]['body']['model'], "example/model-1")
        self.assertEqual(normalized[1]['body']['persona'], "Careful")
