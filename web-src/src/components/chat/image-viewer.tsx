import { useEffect, useState } from 'react'
import { ChevronLeft, ChevronRight, Download, ExternalLink } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { t } from '@/lib/t'
/**
 * v1.4.1: an image opens in the page (like text files) instead of a new tab. It fits the screen;
 * a click switches to its real size (scrollable) and back. With several images in one message,
 * the arrow buttons and the ← → keys move between them.
 */
export function ImageViewer({ images, index, onIndexChange, onClose }: { images: { src: string; name: string; download?: string }[]; index: number | null; onIndexChange: (i: number) => void; onClose: () => void }) {
  const [full, setFull] = useState(false)
  const img = index === null ? null : images[index]
  const many = images.length > 1
  useEffect(() => setFull(false), [index])
  useEffect(() => {
    if (index === null || !many) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'ArrowLeft') onIndexChange((index - 1 + images.length) % images.length)
      if (e.key === 'ArrowRight') onIndexChange((index + 1) % images.length)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [index, many, images.length, onIndexChange])
  return (
    <Dialog open={!!img} onOpenChange={(v) => !v && onClose()}>
      <DialogContent className="flex max-h-[94dvh] w-[calc(100vw-1.5rem)] flex-col gap-3 sm:max-w-[min(94vw,1400px)]">
        {img && (
          <>
            <DialogHeader className="pr-8">
              <DialogTitle className="truncate text-[15px]">{img.name}</DialogTitle>
              <DialogDescription className="flex items-center gap-2 text-[12px]">
                {many && <span className="tabular-nums">{index! + 1} / {images.length}</span>}
                <Button asChild size="xs" variant="outline">
                  <a href={img.src} download={img.download ?? img.name}>
                    <Download />
                    {t('下载')}
                  </a>
                </Button>
                <Button asChild size="xs" variant="ghost">
                  <a href={img.src} target="_blank" rel="noopener noreferrer">
                    <ExternalLink />
                    {t('新窗口打开')}
                  </a>
                </Button>
              </DialogDescription>
            </DialogHeader>
            <div className="relative min-h-0 flex-1 overflow-auto rounded-control bg-background">
              <button
                type="button"
                onClick={() => setFull((v) => !v)}
                aria-label={full ? t('适应屏幕') : t('看原图大小')}
                title={full ? t('点击适应屏幕') : t('点击看原图大小')}
                className={full ? 'block cursor-zoom-out' : 'flex size-full cursor-zoom-in items-center justify-center'}
              >
                <img src={img.src} alt={img.name} className={full ? 'max-w-none' : 'max-h-[calc(94dvh-7rem)] max-w-full object-contain'} />
              </button>
              {many && (
                <>
                  <Button size="icon" variant="secondary" aria-label={t('上一张')} className="absolute top-1/2 left-2 -translate-y-1/2 opacity-80" onClick={() => onIndexChange((index! - 1 + images.length) % images.length)}>
                    <ChevronLeft />
                  </Button>
                  <Button size="icon" variant="secondary" aria-label={t('下一张')} className="absolute top-1/2 right-2 -translate-y-1/2 opacity-80" onClick={() => onIndexChange((index! + 1) % images.length)}>
                    <ChevronRight />
                  </Button>
                </>
              )}
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}

/** An image inside message text (an uploaded picture in Markdown) that opens in the viewer. */
export function ZoomableImage({ src, alt }: { src: string; alt: string }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <img src={src} alt={alt} loading="lazy" onClick={() => setOpen(true)} className="cursor-zoom-in" />
      <ImageViewer images={[{ src, name: alt || t('图片') }]} index={open ? 0 : null} onIndexChange={() => {}} onClose={() => setOpen(false)} />
    </>
  )
}
