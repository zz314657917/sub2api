#!/usr/bin/env python3
"""Opt-in overlay for a standard or local Sub2API Compose installation.

--check performs only an offline, read-only validation. --apply inspects the
existing Compose identity, builds this checkout, stops the dedicated gateway,
initializes *new* volumes offline (or verifies existing volumes), then starts
the overlay. Back up .env, the site data, usdt_database and usdt_credentials
together. Never use down -v. The HTTPS cashier vhost must proxy exclusively to
127.0.0.1:18081; the callback vhost is the site's existing HTTPS endpoint.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parent
KEY = 'TOTP_ENCRYPTION_KEY'
BIND = 'USDT_SITE_BINDING'
BASES = {'standard': 'docker-compose.yml', 'local': 'docker-compose.local.yml'}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def read_env(text, name):
    matches = re.findall(r'(?m)^\s*(?:export\s+)?' + name + r'\s*=([^\r\n]*)', text)
    require(len(matches) <= 1, 'Duplicate .env key: ' + name)
    if not matches:
        return None
    raw = re.split(r'\s+#', matches[0].strip(), maxsplit=1)[0].strip()
    if len(raw) >= 2 and raw[0] == raw[-1] and raw[0] in "'\"":
        return raw[1:-1]
    return raw


def prepare(text, fresh, project, base, environ):
    values = {k: read_env(text, k) for k in (KEY, BIND, 'POSTGRES_PASSWORD', 'JWT_SECRET', 'ADMIN_PASSWORD')}
    additions = {}
    if fresh:
        require(not values[BIND], 'Existing gateway binding: restore the original volumes.')
        for k in (KEY, 'POSTGRES_PASSWORD', 'JWT_SECRET', 'ADMIN_PASSWORD'):
            if not values[k] or (k == 'POSTGRES_PASSWORD' and values[k] == 'change_this_secure_password'):
                additions[k] = secrets.token_hex(32)
                values[k] = additions[k]
            require(values[k].strip(), 'Blank site secret: ' + k)
    for k, v in values.items():
        require(k not in environ or environ[k] == v, 'Conflicting process override: ' + k)
    require(values['POSTGRES_PASSWORD'] not in (None, '', 'change_this_secure_password'), 'Restore POSTGRES_PASSWORD in .env.')
    require(re.fullmatch('[a-fA-F0-9]{64}', values[KEY] or ''), 'Restore the original 64-hex TOTP_ENCRYPTION_KEY. No automatic rotation.')
    binding = hashlib.sha256(f'usdt-v1:{project}:{base}:{values[KEY].lower()}'.encode()).hexdigest()
    require(values[BIND] in (None, binding), 'Site binding mismatch. Restore original key, Compose base and project.')
    if values[BIND] is None:
        additions[BIND] = binding
    for key, value in additions.items():
        if read_env(text, key) is None:
            text += ('' if text.endswith('\n') or not text else '\n') + f'{key}={value}\n'
        else:  # only explicitly fresh, blank/example values, never existing secrets
            text = re.sub(r'(?m)^[ \t]*(?:export[ \t]+)?' + key + r'[ \t]*=[^\r\n]*', f'{key}={value}', text)
    return text, binding


def run(*args):
    # Compose can echo interpolated credentials even on failure. Keep all child
    # output private and only report the failed stage, never the command output.
    proc = subprocess.run(['docker', *args], cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    require(proc.returncode == 0, 'Docker/Compose operation failed; check Docker access, image builds and original data volumes.')
    return proc.stdout.decode('utf-8')


def identity(project, base, fresh, text):
    names = set(run('ps', '-a', '--format', '{{.Names}}').splitlines())
    hosts = [n for n in ('sub2api', 'sub2api-postgres', 'sub2api-redis') if n in names]
    if hosts:
        for container in json.loads(run('inspect', *hosts)):
            labels = container['Config']['Labels'] or {}
            found = labels.get('com.docker.compose.project')
            configs = labels.get('com.docker.compose.project.config_files', '').split(',')
            require(found and not fresh and project in (None, found), 'Existing Compose project mismatch.')
            project = found
            require(Path(configs[0]).name == BASES[base], 'Existing storage mode differs; choose the original --base.')
            if base == 'local':
                require(Path(configs[0]).resolve() == (ROOT / BASES[base]).resolve(), 'Existing bind mount directory differs.')
            dirs = {'/sub2api': ('/app/data', 'data', 'sub2api_data'),
                    '/sub2api-postgres': ('/var/lib/postgresql/data', 'postgres_data', 'postgres_data'),
                    '/sub2api-redis': ('/data', 'redis_data', 'redis_data')}
            target, folder, volume = dirs[container['Name']]
            mounted = next((m for m in container['Mounts'] if m['Destination'] == target), {})
            if base == 'standard':
                require(mounted.get('Name') == project + '_' + volume, 'Unexpected site volume; retain the original storage configuration.')
            else:
                require(mounted.get('Type') == 'bind' and Path(mounted['Source']).resolve() == (ROOT / folder).resolve(),
                        'Unexpected local bind mount. Verify original site directory.')
            if container['Name'] == '/sub2api':
                actual = dict(pair.split('=', 1) for pair in container['Config']['Env'] if '=' in pair)
                require(actual.get(KEY) and actual[KEY] == read_env(text, KEY), 'Restore the active site encryption key before continuing.')
                require(actual.get('DATABASE_PASSWORD') == read_env(text, 'POSTGRES_PASSWORD') and
                        actual.get('JWT_SECRET', '') == (read_env(text, 'JWT_SECRET') or ''),
                        'Restore the active database password and JWT secret before continuing.')
    project = project or ROOT.name.lower()
    require(re.fullmatch('[a-z0-9][a-z0-9_-]*', project), 'Invalid project name.')
    volumes = set(run('volume', 'ls', '--format', '{{.Name}}').splitlines())
    local = [bool((ROOT / d).exists() and any((ROOT / d).iterdir())) for d in ('data', 'postgres_data')]
    named = [project + '_' + n in volumes for n in ('sub2api_data', 'postgres_data')]
    selected, other = (local, named) if base == 'local' else (named, local)
    managed = [project + '_' + n in volumes for n in ('usdt_credentials', 'usdt_database')]
    if fresh:
        redis_dir = ROOT / 'redis_data'
        redis_exists = project + '_redis_data' in volumes or (redis_dir.exists() and any(redis_dir.iterdir()))
        require(not any(selected + other + managed) and not redis_exists and not hosts,
                'Existing data detected. Do not use --new-site.')
    else:
        require(all(selected), 'Cannot identify existing site data. Check original project and --base.')
    require(all(managed) == any(managed), 'Incomplete gateway volumes; restore both originals.')
    require(not read_env(text, BIND) or all(managed), 'Gateway volumes missing. Restore the original pair.')
    require(not all(managed) or read_env(text, BIND), 'Missing site binding; will not adopt gateway volumes.')
    return project, all(managed)


def apply(args, path, text, project):
    project, existing = identity(project, args.base, args.new_site, text)
    updated, binding = prepare(text, args.new_site, project, args.base, os.environ)
    compose = ['compose', '-p', project, '-f', BASES[args.base], '-f', 'docker-compose.usdt.yml']
    # Validate the actual interpolated values before replacing .env or stopping
    # services. Nothing from `config` is sent to stdout or written to logs.
    with tempfile.NamedTemporaryFile(dir=ROOT, prefix='.env.', suffix='.tmp', delete=False) as f:
        tmp = Path(f.name)
        f.write(updated.encode('utf-8'))
        f.flush()
        os.fsync(f.fileno())
    try:
        cfg = json.loads(run(*compose, '--env-file', str(tmp), 'config', '--format', 'json'))
        app = cfg['services']['sub2api']['environment']
        require(app[KEY] == read_env(updated, KEY)
                and cfg['services']['bepusdt']['environment'][BIND] == binding, 'Effective Compose keys differ from .env.')
        if args.new_site:
            require(app.get('ADMIN_PASSWORD') == read_env(updated, 'ADMIN_PASSWORD')
                    and app.get('JWT_SECRET') == read_env(updated, 'JWT_SECRET')
                    and app.get('DATABASE_PASSWORD') == read_env(updated, 'POSTGRES_PASSWORD')
                    and cfg['services']['postgres']['environment'].get('POSTGRES_PASSWORD') == app['DATABASE_PASSWORD'],
                    'Effective Compose site secrets differ from .env.')
        run(*compose, '--env-file', str(tmp), 'build', 'sub2api', 'bepusdt')
        run(*compose, '--env-file', str(tmp), 'stop', 'usdt-cashier', 'bepusdt')
        require((path.read_bytes().decode() if path.exists() else '') == text, '.env changed during preflight.')
        if updated != text:
            os.replace(tmp, path)
    finally:
        tmp.unlink(missing_ok=True)
    try:
        run(*compose, 'run', '--rm', '--no-deps', 'usdt-init', 'check' if existing else 'init')
        run(*compose, 'up', '-d', '--no-build', 'sub2api', 'bepusdt', 'usdt-cashier')
    except (OSError, ValueError):
        raise ValueError('Setup interrupted. Keep .env and both volumes. Restore missing files from backup. '
                         'On a verified first install ONLY, if both new dedicated volumes are still empty, '
                         'repeat compose run --rm --no-deps usdt-init init with the same project and files. '
                         'Otherwise use usdt-init check, then compose up -d. Never reset existing data.') from None
    print('Configure a dedicated HTTPS cashier host -> 127.0.0.1:18081, then open Admin > Payment > USDT.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--base', required=True, choices=BASES)
    parser.add_argument('--project', help='Original Compose project name (-p), when not autodetected')
    parser.add_argument('--new-site', action='store_true', help='Only for an empty installation with no existing site data')
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument('--check', action='store_true', help='Offline validation; no writes or Docker calls')
    mode.add_argument('--apply', action='store_true', help='Build and start the local Compose integration')
    args = parser.parse_args()
    path = ROOT / '.env'
    require(not path.is_symlink(), 'Use the original regular .env file.')
    text = path.read_bytes().decode() if path.exists() else ''
    declared = read_env(text, 'COMPOSE_PROJECT_NAME')
    project = args.project or os.getenv('COMPOSE_PROJECT_NAME') or declared
    require(not declared or declared == project, 'Conflicting Compose project names.')
    if args.check:
        prepare(text, args.new_site, project or ROOT.name.lower(), args.base, os.environ)
        print('Offline preflight passed; Docker identity and volumes checked only on --apply.')
    else:
        apply(args, path, text, project)


if __name__ == '__main__':
    try:
        main()
    except (UnicodeError, json.JSONDecodeError, OSError, KeyError):
        sys.exit('Cannot verify Docker or site files. No credentials displayed.')
    except ValueError as error:
        sys.exit(str(error))
