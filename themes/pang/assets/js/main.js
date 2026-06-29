/*
 * Fluency
 */


// code helper
function codeHelper() {
  'use strict'

  if (!document.queryCommandSupported('copy')) {
    return
  }

  function flashCopyMessage(el, msg) {
    el.textContent = msg
    setTimeout(function () {
      el.innerHTML = `${FluencyCopyIcon}`
    }, 1000)
  }

  function selectText(node) {
    const selection = window.getSelection()
    const range = document.createRange()
    range.selectNodeContents(node)
    selection.removeAllRanges()
    selection.addRange(range)
    return selection
  }

  function addCopyButton(containerEl) {
    const codeBlock = containerEl.querySelector('code[data-lang]')

    if (!codeBlock) {
      return
    }

    const helper = document.createElement('div')
    helper.className = 'code-helper'

    const codeLang = document.createElement('span')
    codeLang.className = 'lang'
    codeLang.textContent = codeBlock.getAttribute('data-lang')


    helper.appendChild(codeLang)
    const codeEl = containerEl.firstElementChild
    copyBtn.addEventListener('click', function () {
      try {
        const selection = selectText(codeEl)
        document.execCommand('copy')
        selection.removeAllRanges()

        flashCopyMessage(copyBtn, 'Copied')
      } catch (e) {
        console && console.log(e)
        flashCopyMessage(copyBtn, "Failed :'(")
      }
    })

    containerEl.insertBefore(helper, codeEl)
  }

  // Add copy button to code blocks
  const highlightBlocks = document.querySelectorAll('.post.single div.highlight')
  Array.prototype.forEach.call(highlightBlocks, addCopyButton)
}

; (function () {
  const body = document.body
  const menuToggler = document.getElementById('navbar-toggler')
  const navbar = document.querySelector('nav.navbar')
  menuToggler.addEventListener('click', function () {
    navbar.classList.toggle('active')
  })

  codeHelper()
})()
