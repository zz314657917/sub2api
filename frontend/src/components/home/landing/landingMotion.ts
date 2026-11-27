import type { ObjectDirective } from 'vue'

const reducedMotion = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches

/** Observers belong to the element, not the app: custom homes and route changes tear them down. */
function onceVisible(
  enter: (el: HTMLElement) => void,
  threshold = 0,
  awaitSelf = false,
): ObjectDirective<HTMLElement> {
  const observers = new WeakMap<HTMLElement, IntersectionObserver>()
  return {
    mounted(el, { modifiers }) {
      if (typeof IntersectionObserver === 'undefined' || reducedMotion()) return
      if (awaitSelf && modifiers.self) el.classList.add('home-await')
      const observer = new IntersectionObserver(entries => {
        if (!entries.some(entry => entry.isIntersecting && entry.intersectionRatio >= threshold)) return
        observer.disconnect()
        observers.delete(el)
        if (reducedMotion()) el.classList.remove('home-await')
        else enter(el)
      }, { threshold })
      observers.set(el, observer)
      observer.observe(el)
    },
    unmounted(el) {
      observers.get(el)?.disconnect()
      observers.delete(el)
    },
  }
}

export const vDesktopLight = onceVisible(el => el.classList.add('desktop-light-entered'), 0.25)

export const vReveal = onceVisible(el => {
  if (el.classList.contains('home-await')) {
    el.classList.remove('home-await')
    el.classList.add('home-enter')
    return
  }
  if (el.matches(':focus-within')) return
  // Keep the card itself stationary; reveal its groups in DOM order.
  Array.from(el.children).forEach((child, index) => {
    if (typeof child.animate !== 'function') return
    const animation = child.animate([
      { opacity: 0, transform: 'translateY(12px)' },
      { opacity: 1, transform: 'translateY(0)' },
    ], { duration: 440, delay: index * 60, easing: 'cubic-bezier(.2,.7,.2,1)', fill: 'backwards' })
    const finish = () => animation.finish()
    child.addEventListener('focusin', finish, { once: true })
    const cleanup = () => child.removeEventListener('focusin', finish)
    animation.finished.then(cleanup, cleanup)
  })
}, 0, true)
