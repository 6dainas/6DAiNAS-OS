/** /mnt/<computer>[/<shared folder>/…]: a shared folder of another computer. The server allows saved connections only. */
export function isRemotePath(path: string): boolean {
  return /^\/mnt\/[^/]+/.test(path)
}
