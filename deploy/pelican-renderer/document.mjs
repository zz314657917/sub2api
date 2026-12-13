import { parse, serialize } from 'parse5';
import { isMainThread, parentPort, workerData } from 'node:worker_threads';

// Only visual markup reaches Chromium. CSS runs under the response CSP; HTML
// navigation, embedded documents, handlers and non-fragment hrefs are never retained.
const html = new Set('html head body style main header footer article section div span p b strong em i small br h1 h2 h3 h4 h5 h6 ol ul li figure figcaption table tbody thead tfoot tr td th pre code'.split(' '));
const svg = new Set('svg g defs desc title symbol use style path rect circle ellipse line polyline polygon text tspan textPath linearGradient radialGradient stop clipPath mask pattern marker filter feGaussianBlur feOffset feMerge feMergeNode feColorMatrix feBlend feFlood feComposite feDropShadow'.split(' '));
const attrs = new Set('id class style lang dir width height x y x1 y1 x2 y2 cx cy r rx ry dx dy d points viewbox preserveaspectratio transform transform-origin fill fill-opacity fill-rule stroke stroke-width stroke-linecap stroke-linejoin stroke-dasharray stroke-dashoffset stroke-opacity opacity color font-family font-size font-weight text-anchor dominant-baseline clip-path clip-rule filter mask marker-start marker-mid marker-end vector-effect offset stop-color stop-opacity gradientunits gradienttransform spreadmethod fx fy fr patternunits patterncontentunits patterntransform maskunits maskcontentunits markerunits markerwidth markerheight refx refy orient filterunits primitiveunits in in2 result stddeviation type values mode flood-color flood-opacity operator k1 k2 k3 k4 colspan rowspan'.split(' '));

export function visualDocument(source) {
  const document = parse(source, { scriptingEnabled: false });
  let nodes = 0;
  function clean(parent, depth) {
    if (depth > 96) throw new Error('document too deep');
    parent.childNodes = (parent.childNodes ?? []).filter(node => {
      if (++nodes > 24000) throw new Error('document too large');
      if (node.nodeName === '#text') return true;
      const isSVG = node.namespaceURI === 'http://www.w3.org/2000/svg';
      const isHTML = node.namespaceURI === 'http://www.w3.org/1999/xhtml';
      if (!(isSVG && svg.has(node.tagName)) && !(isHTML && html.has(node.tagName))) return false;
      if (node.tagName === 'style' && node.childNodes.some(c => c.nodeName !== '#text' || c.value.includes('<'))) return false;
      node.attrs = node.attrs.filter(a => {
        if (isSVG && ['use', 'textPath', 'linearGradient', 'radialGradient', 'pattern'].includes(node.tagName) && a.name === 'href') {
          return (!a.namespace || a.namespace === 'http://www.w3.org/1999/xlink') && /^#[a-z0-9_.:-]+$/i.test(a.value);
        }
        return !a.namespace && attrs.has(a.name.toLowerCase());
      });
      clean(node, depth + 1);
      return true;
    });
  }
  clean(document, 0);
  return '<!DOCTYPE html>' + serialize(document);
}

// Parsing is untrusted CPU work. Never run it in the HTTP event loop; the
// render deadline can terminate this worker even during synchronous parsing.
if (!isMainThread) parentPort.postMessage(visualDocument(workerData));
