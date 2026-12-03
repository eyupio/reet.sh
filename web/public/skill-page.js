// The public page of a published skill (internal/api/hosted.go). The page works without this file; it adds the
// theme a visitor chose in reet, one-at-a-time install ways, and Copy buttons.
(function () {
  var root = document.documentElement
  try {
    var theme = localStorage.getItem('reet-theme')
    if (theme === 'dark' || theme === 'light') root.dataset.theme = theme
  } catch (e) { /* storage blocked: the system theme stands */ }

  function ready() {
    root.classList.add('js')
    var ways = Array.prototype.slice.call(document.querySelectorAll('[data-way]'))
    var tabs = Array.prototype.slice.call(document.querySelectorAll('[data-show]'))
    var bar = document.querySelector('[data-switch]')
    function show(name, focus) {
      tabs.forEach(function (t) {
        var on = t.getAttribute('data-show') === name
        t.setAttribute('aria-selected', String(on))
        t.tabIndex = on ? 0 : -1
        if (on && focus) t.focus()
      })
      ways.forEach(function (w) { w.hidden = w.getAttribute('data-way') !== name })
    }
    if (bar && tabs.length) {
      bar.hidden = false
      tabs.forEach(function (t, i) {
        t.addEventListener('click', function () { show(t.getAttribute('data-show')) })
        t.addEventListener('keydown', function (e) {
          if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
          e.preventDefault()
          show(tabs[(i + (e.key === 'ArrowRight' ? 1 : tabs.length - 1)) % tabs.length].getAttribute('data-show'), true)
        })
      })
      show(tabs[0].getAttribute('data-show'))
    }

    document.querySelectorAll('[data-copy]').forEach(function (button) {
      var code = button.parentNode.querySelector('code')
      var label = button.textContent
      button.hidden = false
      button.addEventListener('click', function () {
        function done(ok) {
          if (!ok) {
            var range = document.createRange()
            range.selectNodeContents(code)
            var sel = getSelection()
            sel.removeAllRanges()
            sel.addRange(range)
          }
          button.classList.add('done')
          button.textContent = ok ? '✓ Copied' : 'Selected, press Ctrl+C'
          clearTimeout(button._reset)
          button._reset = setTimeout(function () { button.classList.remove('done'); button.textContent = label }, 1800)
        }
        if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(code.textContent).then(function () { done(true) }, function () { done(false) })
        else done(false)
      })
    })
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', ready)
  else ready()
})()
