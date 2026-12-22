import { Fragment } from 'react'

/** A sentence with React content in place of `{name}`, so translators control the word order. */
export function Rich({ template, values }: { template: string; values: Record<string, React.ReactNode> }) {
  return (
    <>
      {template.split(/(\{[A-Za-z0-9_]+\})/).map((part, index) => {
        const name = /^\{([A-Za-z0-9_]+)\}$/.exec(part)?.[1]
        return <Fragment key={index}>{name && Object.hasOwn(values, name) ? values[name] : part}</Fragment>
      })}
    </>
  )
}
