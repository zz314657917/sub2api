type Field = [path: string, description: string]

export type TextApiProtocol = {
  key: `protocol-${string}`
  label: string
  path: string
  content: {
    intro: string
    request: Field[]
    response: Field[]
    samples: { lang: 'cURL' | 'Python' | 'JavaScript'; source: string }[]
    example: unknown
  }
}

const defaultSite = 'https://ai.3zapi.com'
const bearer = { Authorization: 'Bearer $SUB2API_KEY' }
const model: Field = ['model', '填入当前密钥有权通过此接口调用的模型 ID。']
const messages: Field = ['messages', '按对话顺序传入消息；本例使用 role 为 user 的消息，content 为问题文本。']
const question = '请用一句话介绍月球。'
const answer = '月球是地球的天然卫星。'
const chatPath = '/v1/chat/completions'
const messagesPath = '/v1/messages'
const geminiPath = '/v1beta/models/{model}:generateContent'
const responsesPath = '/v1/responses'

type Headers = Record<string, string>
type Body = Record<string, unknown>

function curl(path: string, headers: Headers, body: Body, streaming: boolean): string {
  const url = '${SITE_URL:-' + defaultSite + '}' + path.replace('{model}', '${MODEL}')
  // An unquoted here-document lets the shell expand $MODEL inside the JSON string.
  return [
    `curl -sS${streaming ? ' -N' : ''} -X POST "${url}"`,
    ...Object.entries(headers).map(([name, value]) => `  -H "${name}: ${value}"`),
    "  --data-binary @- <<EOF",
  ].join(' \\\n') + `\n${JSON.stringify(body, null, 2)}\nEOF`
}

// Keep each top-level field on its own line in the copyable request literals.
function literal(fields: Body, language: 'python' | 'js'): string {
  const python = language === 'python'
  const entries = Object.entries(fields).map(([name, value]) => {
    let code = JSON.stringify(value)
    if (value === '$MODEL') code = 'model'
    if (value === '$SUB2API_KEY') code = 'key'
    if (value === 'Bearer $SUB2API_KEY') code = python ? 'f"Bearer {key}"' : '`Bearer ${key}`'
    if (python && typeof value === 'boolean') code = value ? 'True' : 'False'
    return `  ${JSON.stringify(name)}: ${code},`
  })
  return `{\n${entries.join('\n')}\n}`
}

const pythonStream = `    data = []
    for line in TextIOWrapper(response, encoding="utf-8-sig"):
        line = line.rstrip("\\n")
        if line.startswith("data:"):
            data.append(line[5:].removeprefix(" "))
        elif not line and data:
            event = "\\n".join(data)
            data.clear()
            if event == "[DONE]":
                break
            for choice in json.loads(event).get("choices", [])[:1]:
                print(choice["delta"].get("content") or "", end="", flush=True)`

const jsStream = `const body = Readable.fromWeb(response.body).setEncoding("utf8");
const lines = createInterface({ input: body, crlfDelay: Infinity });
let data = [];
try {
  for await (const line of lines) {
    if (line.startsWith("data:")) data.push(line.slice(5).replace(/^ /, ""));
    else if (!line && data.length) {
      const event = data.join("\\n");
      data = [];
      if (event === "[DONE]") break;
      process.stdout.write(JSON.parse(event).choices?.[0]?.delta?.content ?? "");
    }
  }
} finally {
  body.destroy();
}`

function samples(path: string, auth: Headers, body: Body): TextApiProtocol['content']['samples'] {
  const headers = { ...auth, 'Content-Type': 'application/json' }
  const streaming = body.stream === true
  const modelInPath = path.includes('{model}')
  const python = `import json
import os
${streaming ? 'from io import TextIOWrapper\n' : ''}${modelInPath ? 'from urllib.parse import quote\n' : ''}from urllib.request import Request, urlopen

key = os.environ["SUB2API_KEY"]
model = os.environ["MODEL"]
site = os.getenv("SITE_URL") or "${defaultSite}"
url = f"{site}${path.replace('{model}', "{quote(model, safe='')}")}"
headers = ${literal(headers, 'python')}
payload = ${literal(body, 'python')}
request = Request(url, data=json.dumps(payload).encode(), headers=headers)
with urlopen(request) as response:
${streaming ? pythonStream : '    print(json.load(response))'}`
  const javascript = `// Node.js 18+ (.mjs)
${streaming ? 'import { createInterface } from "node:readline";\nimport { Readable } from "node:stream";\n\n' : ''}const { SUB2API_KEY: key, MODEL: model, SITE_URL } = process.env;
if (!key || !model) throw new Error("Set SUB2API_KEY and MODEL");
const site = SITE_URL || "${defaultSite}";
const url = \`\${site}${path.replace('{model}', '${encodeURIComponent(model)}')}\`;
const headers = ${literal(headers, 'js')};
const payload = ${literal(body, 'js')};
const response = await fetch(url, { method: "POST", headers, body: JSON.stringify(payload) });
if (!response.ok) throw new Error(\`HTTP \${response.status}: \${await response.text()}\`);
${streaming ? jsStream : 'console.log(await response.json());'}`
  return [
    { lang: 'cURL', source: curl(path, headers, body, streaming) },
    { lang: 'Python', source: python },
    { lang: 'JavaScript', source: javascript },
  ]
}

function chat(stream: boolean): TextApiProtocol {
  return {
    key: stream ? 'protocol-chat-stream' : 'protocol-chat',
    label: `通用对话（${stream ? '流式' : '非流式'}）`,
    path: chatPath,
    content: {
      intro: stream ? '边生成边显示：逐条读取 SSE 事件，不要把整个响应当作一个 JSON 对象。' : '等待生成结束后，一次读取包含完整回复的 JSON 对象。',
      request: [model, messages, ['stream', stream ? '显式设为 true，使用 curl -N 关闭输出缓冲。' : '显式设为 false，返回单个 JSON 响应。']],
      response: stream ? [
        ['choices[0].delta.content', '从每条 data 事件中取出非空文本，按接收顺序拼接。角色或结束事件可以没有文本。'],
        ['data: [DONE]', '流结束标记，不是 JSON；收到后停止读取。'],
      ] : [
        ['choices[0].message.content', '第一条候选消息的完整文本。'],
        ['choices[0].finish_reason', '该候选结束生成的原因。'],
      ],
      samples: samples(chatPath, bearer, { model: '$MODEL', messages: [{ role: 'user', content: question }], stream }),
      example: stream
        ? `data: ${JSON.stringify({ choices: [{ index: 0, delta: { content: answer }, finish_reason: null }] })}\n\ndata: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}\n\ndata: [DONE]`
        : { choices: [{ message: { role: 'assistant', content: answer }, finish_reason: 'stop' }] },
    },
  }
}

export const textApiProtocols: TextApiProtocol[] = [
  chat(true),
  chat(false),
  {
    key: 'protocol-messages', label: 'Claude 消息接口', path: messagesPath,
    content: {
      intro: '发送对话消息并设定输出上限。回复由多个内容块组成，读取文本时按类型筛选。',
      request: [model, messages, ['max_tokens', '本次最多生成的 token 数；示例设为 128。']],
      response: [
        ['content[].text', '只读取 type 为 text 的内容块，并按顺序拼接。'],
        ['stop_reason', '例如 end_turn 表示本轮回复结束。'],
      ],
      samples: samples(messagesPath, { 'x-api-key': '$SUB2API_KEY', 'anthropic-version': '2023-06-01' }, {
        model: '$MODEL', max_tokens: 128, messages: [{ role: 'user', content: question }],
      }),
      example: { type: 'message', role: 'assistant', content: [{ type: 'text', text: answer }], stop_reason: 'end_turn' },
    },
  },
  {
    key: 'protocol-gemini', label: 'Gemini generateContent', path: geminiPath,
    content: {
      intro: '用 URL 中的模型 ID 调用 generateContent，输入和回复都按 parts 组织。',
      request: [
        ['{model}', '路径参数。MODEL 只填模型 ID，不带 models/ 前缀。'],
        ['contents[].role', '本例用 user 表示用户输入。'],
        ['contents[].parts[].text', '每个文本片段放在一个 part 的 text 中。'],
      ],
      response: [
        ['candidates[].content.parts[].text', '选择一个候选，按顺序读取其中的文本片段。'],
        ['candidates[].finishReason', '该候选结束生成的原因。'],
      ],
      samples: samples(geminiPath, { 'x-goog-api-key': '$SUB2API_KEY' }, { contents: [{ role: 'user', parts: [{ text: question }] }] }),
      example: { candidates: [{ content: { role: 'model', parts: [{ text: answer }] }, finishReason: 'STOP' }] },
    },
  },
  {
    key: 'protocol-responses', label: 'OpenAI Responses', path: responsesPath,
    content: {
      intro: '用 input 直接提交文本。从 output 中找到回复消息，而不是读取 Chat Completions 的 choices。',
      request: [model, ['input', '本例传入一个字符串作为用户输入。'], ['stream', '本例设为 false，一次读取完整响应。']],
      response: [
        ['output[].content[].text', '先选择 type 为 message 的输出项，再读取 type 为 output_text 的内容块。'],
        ['status', '响应的状态，例如 completed。'],
      ],
      samples: samples(responsesPath, bearer, { model: '$MODEL', input: question, stream: false }),
      example: { status: 'completed', output: [{ type: 'message', role: 'assistant', content: [{ type: 'output_text', text: answer }] }] },
    },
  },
]
