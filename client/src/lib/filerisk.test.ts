import { describe, expect, it } from 'vitest'
import { fileExt, isProgramFile, plainFileName } from './filerisk'

describe('program files', () => {
  it('flags programs, scripts and macro documents', () => {
    for (const n of ['setup.exe', 'FreeMod.MSI', 'run.bat', 'game.AppImage', 'report.docm', 'link.lnk', 'x.ps1', 'tool.jar'])
      expect(isProgramFile(n), n).toBe(true)
  })
  it('leaves pictures, documents and archives alone', () => {
    for (const n of ['cat.png', 'notes.txt', 'report.pdf', 'song.ogg', 'pack.zip', 'README', '.exe'])
      expect(isProgramFile(n), n).toBe(false)
  })
  it('sees through double extensions, trailing dots and right-to-left tricks', () => {
    expect(isProgramFile('photo.jpg.exe')).toBe(true)
    expect(isProgramFile('photo.exe. . ')).toBe(true)
    const rlo = 'holiday‮gpj.exe' // displays as 'holidayexe.jpg'
    expect(isProgramFile(rlo)).toBe(true)
    expect(plainFileName(rlo)).toBe('holidaygpj.exe')
    expect(fileExt('a.TAR.GZ')).toBe('gz')
  })
})
