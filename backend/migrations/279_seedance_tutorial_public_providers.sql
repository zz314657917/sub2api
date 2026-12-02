-- Only update the shipped body from 274, never an administrator's edited copy.
UPDATE tutorial_pages
SET content_md = replace(replace(replace(replace(content_md,
    '官方满血版按视频 Token 计费，特价版按秒计费', '官方满血版（`3zapi`）按视频 Token 计费，特价版（`3zapi_v2`）按秒计费'),
    'globalaiopc_v2', '3zapi_v2'),
    'ark', '3zapi'),
    'Ark 仍需', '官方满血版仍需'),
    updated_at = NOW()
WHERE slug = 'seedance-video'
  AND md5(replace(content_md, E'\r\n', E'\n')) = '67866692fbfd89ea6637596bdddf9e11';
