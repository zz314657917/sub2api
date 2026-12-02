export type SchemaSpec = {
  $ref?: string
  type?: string
  format?: string
  description?: string
  nullable?: boolean
  enum?: unknown[]
  required?: string[]
  properties?: Record<string, SchemaSpec>
  items?: SchemaSpec
}

export type ParameterSpec = {
  name: string
  in: 'header' | 'path' | 'query' | 'cookie'
  required?: boolean
  description?: string
  schema: SchemaSpec
}

export type RequestSpec = {
  parameters?: (ParameterSpec | { $ref: string })[]
  requestBody?: { required?: boolean; content: Record<string, { schema: SchemaSpec }> }
}

export type SpecComponents = {
  parameters: Record<string, ParameterSpec>
  schemas: Record<string, SchemaSpec>
  responses: Record<string, ResponseSpec>
  securitySchemes: { SiteApiKey: { description: string } }
}

export function componentName(ref: string | undefined, section: keyof SpecComponents): string | undefined {
  const prefix = `#/components/${section}/`
  return ref?.startsWith(prefix) ? ref.slice(prefix.length).replace(/~1/g, '/').replace(/~0/g, '~') : undefined
}

export type ResponseSpec = {
  $ref?: string
  description?: string
  content?: Record<string, {
    schema?: SchemaSpec
    example?: unknown
    examples?: Record<string, { summary: string; value: unknown }>
  }>
}
