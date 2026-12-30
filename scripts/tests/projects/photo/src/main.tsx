import { useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import './style.css'

function Studio() {
  const [photo, setPhoto] = useState<ImageBitmap>()
  const [light, setLight] = useState(100)
  const [contrast, setContrast] = useState(100)
  const [original, setOriginal] = useState(false)
  const [error, setError] = useState('')
  const canvas = useRef<HTMLCanvasElement>(null)
  useEffect(() => {
    if (!photo || !canvas.current) return
    const output = canvas.current
    output.width = photo.width
    output.height = photo.height
    const ctx = output.getContext('2d')!
    ctx.filter = original ? 'none' : `brightness(${light}%) contrast(${contrast}%)`
    ctx.drawImage(photo, 0, 0)
    console.log('Rendered', original ? 'Before' : 'After', light, contrast, ctx.getImageData(0,0,1,1).data[0])
  }, [photo, light, contrast, original])

  async function open(file?: File) {
    if (!file) return
    try {
      const bitmap = await createImageBitmap(file)
      photo?.close()
      setPhoto(bitmap)
      setOriginal(false)
      setError('')
    } catch { setError('Không đọc được ảnh.') }
  }

  function save() {
    canvas.current?.toBlob(blob => {
      if (!blob) return
      const link = document.createElement('a')
      link.download = 'edited.png'
      link.href = URL.createObjectURL(blob)
      link.click()
      setTimeout(() => URL.revokeObjectURL(link.href), 2000)
    })
  }

  return <main>
    <header><strong>Phòng ảnh</strong><button disabled={!photo || original} onClick={save}>Xuất PNG</button></header>
    <input type="file" accept="image/png,image/jpeg" onChange={event => open(event.target.files?.[0])}/>
    <div className="stage">{!photo && <span>{error || 'Chọn ảnh để bắt đầu'}</span>}
      <canvas hidden={!photo} ref={canvas}/></div>
    <button disabled={!photo} onClick={()=>setOriginal(!original)}>{original ? 'After' : 'Before'}</button>
    <label>Độ sáng · {light}%<input type="range" min="0" max="200" value={light} onChange={event=>setLight(+event.target.value)}/></label>
    <label>Tương phản · {contrast}%<input type="range" min="0" max="200" value={contrast} onChange={event=>setContrast(+event.target.value)}/></label>
  </main>
}
createRoot(document.getElementById('root')!).render(<Studio/>)
