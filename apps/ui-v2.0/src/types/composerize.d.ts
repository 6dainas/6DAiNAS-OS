declare module 'composerize' {
  /** Turns a `docker run` command into the text of a Compose file. */
  export default function composerize(command: string): string
}
