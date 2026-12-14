import importlib.util
import json
from pathlib import Path
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch


spec = importlib.util.spec_from_file_location('usdt_setup', Path(__file__).resolve().parents[1] / 'usdt-one-stop.py')
setup = importlib.util.module_from_spec(spec)
spec.loader.exec_module(setup)


class ManagedUSDTSetup(unittest.TestCase):
    def test_new_site_stable_and_existing_env_preserved(self):
        base = '# do not change\r\nOTHER="keep me"\r\nPOSTGRES_PASSWORD=existing\r\nJWT_SECRET=old\r\n'
        text, binding = setup.prepare(base, True, 'original', 'local', {})
        self.assertTrue(text.startswith(base))
        self.assertEqual(len(setup.read_env(text, setup.KEY)), 64)
        again, same = setup.prepare(text, False, 'original', 'local', {})
        self.assertTrue(text == again and binding == same)
        for project, storage in [('wrong', 'local'), ('original', 'standard')]:
            with self.assertRaises(ValueError):
                setup.prepare(text, False, project, storage, {})
        with self.assertRaises(ValueError):
            setup.prepare(base, False, 'original', 'local', {})
        with self.assertRaises(ValueError):
            setup.prepare(text, False, 'original', 'local', {setup.KEY: 'x' * 64})

    def test_new_site_rejects_blank_overrides(self):
        template = 'ADMIN_PASSWORD=\nJWT_SECRET=\nPOSTGRES_PASSWORD=change_this_secure_password\n'
        for key in ('ADMIN_PASSWORD', 'JWT_SECRET', 'POSTGRES_PASSWORD'):
            with self.subTest(key=key), self.assertRaisesRegex(ValueError, 'Conflicting process override'):
                setup.prepare(template, True, 'test', 'standard', {key: setup.read_env(template, key)})
            with self.subTest(blank=key), self.assertRaises(ValueError):
                setup.prepare(f'{key}="   "\n', True, 'test', 'local', {})

    def test_failure_before_init_preserves_env(self):
        with tempfile.TemporaryDirectory() as root, patch.object(setup, 'ROOT', Path(root)):
            path = Path(root) / '.env'
            original = 'POSTGRES_PASSWORD=original\n'
            path.write_bytes(original.encode())

            def fake(*args):
                if 'config' in args:
                    tmp = Path(args[args.index('--env-file') + 1]).read_text()
                    app = {key: setup.read_env(tmp, key) for key in (setup.KEY, 'ADMIN_PASSWORD', 'JWT_SECRET')}
                    app['DATABASE_PASSWORD'] = setup.read_env(tmp, 'POSTGRES_PASSWORD')
                    if override:
                        app[override] = ''
                    return json.dumps({'services': {'sub2api': {'environment': app},
                                                   'postgres': {'environment': {'POSTGRES_PASSWORD': 'original'}},
                                                   'bepusdt': {'environment': {setup.BIND: setup.read_env(tmp, setup.BIND)}}}})
                self.assertIn('build', args)
                raise ValueError('build failed')

            with patch.object(setup, 'identity', return_value=('test', False)), patch.object(setup, 'run', side_effect=fake), patch.dict(setup.os.environ, {}, clear=True):
                for override in ('ADMIN_PASSWORD', 'JWT_SECRET', 'DATABASE_PASSWORD', None):
                    expected = 'Effective Compose site secrets' if override else 'build failed'
                    with self.subTest(override=override), self.assertRaisesRegex(ValueError, expected):
                        setup.apply(SimpleNamespace(base='standard', new_site=True), path, original, None)
            self.assertTrue(path.read_bytes() == original.encode())
            self.assertEqual(list(Path(root).iterdir()), [path])

    def test_new_site_rejects_redis_only_remnants(self):
        with tempfile.TemporaryDirectory() as root, patch.object(setup, 'ROOT', Path(root)):
            redis = Path(root) / 'redis_data'
            redis.mkdir()
            for base in setup.BASES:
                with self.subTest(base=base), patch.object(setup, 'run', side_effect=['', 'other_redis_data\n']):
                    self.assertEqual(setup.identity('test', base, True, ''), ('test', False))
                with self.subTest(base=base), patch.object(setup, 'run', side_effect=['', 'test_redis_data\n']):
                    with self.assertRaisesRegex(ValueError, 'Existing data detected'):
                        setup.identity('test', base, True, '')
            (redis / 'dump.rdb').touch()
            for base in setup.BASES:
                with self.subTest(base=base), patch.object(setup, 'run', side_effect=['', '']):
                    with self.assertRaisesRegex(ValueError, 'Existing data detected'):
                        setup.identity('test', base, True, '')

    def test_no_adoption_or_rotation(self):
        text, _ = setup.prepare('', True, 'test', 'standard', {})
        for suffix in ['', 'test_usdt_database\n']:
            with patch.object(setup, 'run', side_effect=['', 'test_postgres_data\ntest_sub2api_data\n' + suffix]):
                with self.assertRaises(ValueError):
                    setup.identity('test', 'standard', False, text)
        with patch.object(setup, 'run', side_effect=['', 'test_postgres_data\n']):
            with self.assertRaises(ValueError):
                setup.identity('test', 'standard', True, '')


if __name__ == '__main__':
    unittest.main()
