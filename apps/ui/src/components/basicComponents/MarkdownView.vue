<script>
// Read-only markdown preview (app store description, app tips). The HTML
// comes from renderMarkdown(), which sanitises it with DOMPurify. Its styles
// (assets/css/markdown-body.css) are imported globally in main.js.
import { renderMarkdown } from '@/plugins/markdown'

export default {
  name: 'MarkdownView',
  props: {
    value: {
      type: String,
      default: '',
    },
  },
  computed: {
    html() {
      return renderMarkdown(this.value)
    },
  },
  render(h) {
    return h('div', { class: 'github-markdown-body', domProps: { innerHTML: this.html } })
  },
}
</script>
