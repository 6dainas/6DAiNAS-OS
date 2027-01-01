import JSZip from 'jszip'
import { describe, expect, it } from 'vitest'
import { columnName, readWorkbook, slidesPage, wordPage } from './office'

const R = 'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"'
const rels = (...items: Array<[string, string, string]>): string =>
  `<Relationships>${items.map(([id, type, target]) => `<Relationship Id="${id}" Type="http://x/${type}" Target="${target}"/>`).join('')}</Relationships>`

async function pack(files: Record<string, string>): Promise<ArrayBuffer> {
  const zip = new JSZip()
  for (const [name, text] of Object.entries(files)) zip.file(name, text)
  return zip.generateAsync({ type: 'arraybuffer' })
}

describe('readWorkbook', () => {
  const book = (sheet: string, date1904 = '') => pack({
    'xl/workbook.xml': `<workbook ${R}><workbookPr ${date1904}/><sheets><sheet name="Costs" r:id="a"/><sheet name="Secret" state="hidden" r:id="a"/></sheets></workbook>`,
    'xl/_rels/workbook.xml.rels': rels(['a', 'worksheet', 'worksheets/sheet1.xml'], ['b', 'sharedStrings', '/xl/sharedStrings.xml'], ['c', 'styles', 'styles.xml']),
    'xl/sharedStrings.xml': '<sst><si><t>Name</t></si><si><r><t>two </t></r><r><t>parts</t></r><rPh><t>aid</t></rPh></si></sst>',
    'xl/styles.xml': '<styleSheet><numFmts><numFmt numFmtId="164" formatCode="[Red]yyyy\\-mm"/><numFmt numFmtId="165" formatCode="0.00 &quot;days&quot;"/><numFmt numFmtId="166" formatCode="[h]:mm"/></numFmts>'
      + '<cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="164"/><xf numFmtId="165"/><xf numFmtId="10"/><xf numFmtId="22"/><xf numFmtId="166"/></cellXfs></styleSheet>',
    'xl/worksheets/sheet1.xml': `<worksheet><sheetData>${sheet}</sheetData></worksheet>`,
  })

  it('shows text, numbers and dates the way Excel does, in their own cells', async () => {
    const sheets = await readWorkbook(await book('<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row>'
      + '<row r="4"><c r="A4"><v>0.30000000000000004</v></c><c r="B4" s="1"><v>46388</v></c><c r="C4" s="2"><v>46388</v></c><c r="D4" s="3"><v>2</v></c><c r="E4" s="4"><v>0.125</v></c><c r="F4" s="5"><v>46388.5</v></c><c r="G4" s="6"><v>1.5</v></c><c r="H4" t="b"><v>1</v></c></row>'))
    expect(sheets.map((sheet) => sheet.name)).toEqual(['Costs'])
    expect(sheets[0].columns.join('')).toBe('ABCDEFGH')
    expect(sheets[0].rows).toEqual([
      { number: 1, cells: ['Name', '', 'two parts', '', '', '', '', ''] },
      { number: 4, cells: ['0.3', '2027-01-01', '2027-01-01', '2', '12.5%', '2027-01-01 12:00:00', '36:00:00', 'TRUE'] },
    ])
  })

  it('reads the older Mac calendar', async () => {
    const [sheet] = await readWorkbook(await book('<row r="1"><c r="A1" s="1"><v>0</v></c></row>', 'date1904="1"'))
    expect(sheet.rows[0].cells).toEqual(['1904-01-01'])
  })

  it('names columns past Z', () => expect([0, 25, 26, 701, 702].map(columnName)).toEqual(['A', 'Z', 'AA', 'ZZ', 'AAA']))
})

describe('slidesPage', () => {
  it('puts text in the place the layout gives it, and as text only', async () => {
    const html = await slidesPage(await pack({
      'ppt/presentation.xml': `<p:presentation xmlns:p="p" ${R}><p:sldSz cx="1000" cy="500"/><p:sldIdLst><p:sldId id="256" r:id="s"/></p:sldIdLst></p:presentation>`,
      'ppt/_rels/presentation.xml.rels': rels(['s', 'slide', 'slides/slide1.xml']),
      'ppt/slides/_rels/slide1.xml.rels': rels(['l', 'slideLayout', '../slideLayouts/one.xml']),
      'ppt/slides/slide1.xml': '<p:sld xmlns:p="p" xmlns:a="a"><p:spTree><p:sp><p:nvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:p><a:r><a:t>&lt;script&gt;x()&lt;/script&gt;</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:sld>',
      'ppt/slideLayouts/one.xml': '<p:l xmlns:p="p" xmlns:a="a"><p:sp><p:nvSpPr><p:nvPr><p:ph type="ctrTitle"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="100" y="50"/><a:ext cx="500" cy="250"/></a:xfrm></p:spPr></p:sp></p:l>',
    }))
    const page = new DOMParser().parseFromString(html, 'text/html')
    expect(page.querySelector('.shape')?.getAttribute('style')).toBe('left:10.000%;top:10.000%;width:50.000%;height:50.000%')
    expect(page.querySelector('.shape')?.textContent).toBe('<script>x()</script>')
    expect(page.querySelectorAll('script')).toHaveLength(0)
  })
})

it('explains a file that is not what its name says', async () => {
  await expect(wordPage(new TextEncoder().encode('not a zip').buffer as ArrayBuffer)).rejects.toThrow('damaged')
  await expect(readWorkbook(await pack({ 'a.txt': 'x' }))).rejects.toThrow('not an Excel file')
})
