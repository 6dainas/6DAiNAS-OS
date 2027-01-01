import { parse } from 'yaml'
import { describe, expect, it } from 'vitest'
import { composeFromDockerRun, readShellCommand } from './docker-run'

describe('composeFromDockerRun', () => {
  it('keeps the ports, volumes and variables, and names the app after the container', async () => {
    const { yaml, notes } = await composeFromDockerRun(`$ sudo docker run -d \\
      --name My.Web \\  # the name
      -p 53:53/udp -p 127.0.0.1:8080:80 \\
      -v /DATA/AppData/web:/data -v db:/db:ro \\
      -e 'PASS=a$b#c "d"' -e TZ=$TZ --restart unless-stopped nginx:stable`.replace('\\  # the name', '\\'))
    const compose = parse(yaml)
    expect(compose.name).toBe('my-web')
    expect(compose.services.nginx).toEqual({
      container_name: 'My.Web',
      ports: ['53:53/udp', '127.0.0.1:8080:80'],
      volumes: ['/DATA/AppData/web:/data', 'db:/db:ro'],
      environment: ['PASS=a$$b#c "d"', 'TZ=${TZ}'],
      restart: 'unless-stopped',
      image: 'nginx:stable',
    })
    expect(compose.volumes).toEqual({ db: { name: 'db' } })
    expect(compose['x-casaos']).toEqual({ main: 'nginx', title: { en_us: 'My.Web' }, port_map: '8080' })
    expect(notes).toEqual(['Uninstalling the app also deletes its Docker volumes: db.'])
  })

  it('moves relative folders to /DATA/AppData, and says what it left out or renamed', async () => {
    const { yaml, notes } = await composeFromDockerRun('docker run -P -v ./conf/../data:/data --mount type=bind,source=./m,target=/m nginx', ['nginx'])
    const compose = parse(yaml)
    expect(compose.name).toBe('nginx-2')
    expect(compose.services.nginx.volumes[0]).toBe('/DATA/AppData/nginx-2/data:/data')
    expect(compose.services.nginx.volumes[1].source).toBe('/DATA/AppData/nginx-2/m')
    expect(notes.join(' ')).toMatch(/left out: -P.*called nginx-2.*\.\/m is now/)
  })

  it.each([
    ['hello', 'starts with docker run'],
    ['docker run -p 80:80', 'no image'],
    ['docker run -v $PWD/x:/x -e "ID=$(id -u)" nginx', 'does not know the value of $PWD, $(…)'],
    ['docker run nginx && docker run redis', 'one docker run command only'],
    ['docker run nginx\ndocker run redis', 'one docker run command only'],
    ["docker run -e 'A=b nginx", 'never closed'],
    ['docker run -v ~/x:/x nginx', 'full path'],
  ])('refuses %s', async (command, message) => {
    await expect(composeFromDockerRun(command)).rejects.toThrow(message)
  })
})

describe('readShellCommand', () => {
  it('joins lines and drops comments between options', () => {
    expect(readShellCommand('docker run `# web` \\\n  -p 80:80 `\n nginx # done\n').replace(/\s+/g, ' ')).toBe('docker run -p 80:80 nginx')
  })
})
