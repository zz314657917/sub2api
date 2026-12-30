<template>
  <div class="pixel-scene" :class="[`scene-${chapter}`, { 'scene-active': active }]" :data-scene="chapter" aria-hidden="true">
    <svg class="pixel-sky" viewBox="0 0 300 180" preserveAspectRatio="none" focusable="false">
      <template v-if="chapter === 'cover' || chapter === 'meeting' || chapter === 'save'">
        <g v-for="(cloud, i) in clouds" :key="i" :transform="`translate(${cloud[0]} ${cloud[1]}) scale(${cloud[2]})`">
          <g class="cloud-drift" :style="{ '--delay': `${i * -1.3}s` }">
            <path d="M-31 4h6v-4h7v-4h11v-7h13v-5h15v4h9v7h9v5h10v4h7v5h-77Z" fill="var(--cloud)" />
            <path d="M-22 6h13v-4H4v3h24v-3h11v2h7v5h-77V7h9Z" fill="var(--cloud-shadow)" />
          </g>
        </g>
      </template>
      <template v-else-if="chapter !== 'compute' && chapter !== 'identity'">
        <path :d="stardust" fill="#eee0ff" opacity=".36" />
        <g v-for="(point, i) in stars" :key="i" :transform="`translate(${point[0]} ${point[1]}) scale(${point[2]})`">
          <path class="sky-star" :d="starPath" fill="#ffe9ac" :style="{ '--delay': `${i * -.43}s` }" />
        </g>
      </template>
      <template v-else>
        <g v-if="chapter === 'compute'" fill="#ffc69b">
          <path :d="stardust" opacity=".23" />
          <path v-for="(point, i) in factorySparks" :key="i" class="sky-star" :d="starPath"
            :transform="`translate(${point[0]} ${point[1]}) scale(${point[2]})`" :style="{ '--delay': `${i * -.65}s` }" />
        </g>
        <path v-else d="M0 0h49v7H35v17H21v19H11v29H0Zm300 0h-49v7h14v17h14v19h10v29h11Z" fill="#20162e" opacity=".62" />
      </template>
    </svg>

    <div class="pixel-ground">
      <!-- Background geometry stretches to the frame. The sprite and its props use a separate, undistorted layer. -->
      <svg class="pixel-land" viewBox="0 0 300 130" preserveAspectRatio="none" focusable="false">
        <template v-if="chapter === 'cover'">
          <path class="dawn-sun" d="M112 61V49h5V37h9v-9h12v-5h24v5h12v9h9v12h5v12Z" fill="#fff4b9" />
          <path d="M0 90h22v-9h18v-8h27v-8h18v-8h26v-9h22v-5h31v5h21v9h18v10h32v9h28v9h37v45H0Z" fill="#c681a4" />
          <path d="M0 82h16v-8h19v-9h17v-6h14v8h20v7h24v7h28v5h28v-3h12v-7h18v-4h20v-9h23v-7h20v6h17v8h24v60H0Z" fill="#755b85" />
          <path d="M0 97h39v-6h41v4h29v-4h36v6h47v-6h34v5h32v-6h42v40H0Z" fill="#55506e" />
          <path d="M80 103h37v2H80Zm49-6h29v2h-29Zm10 14h51v2h-51Zm48-8h29v2h-29Z" fill="#f7b090" opacity=".8" />
          <path d="M0 110h43v-6h40v4h23v6h85v-5h32v-7h44v7h33v21H0Z" fill="#3e3456" />
          <path d="M0 115h32v-3h28v-2h29v3h25v3h73v-3h27v-2h31v2h31v3h24v14H0Z" fill="#302541" />
          <path d="M38 114h44v2H38Zm48 3h128v2H86Zm130-4h49v2h-49Z" fill="#e89d83" />
          <g fill="#352c54"><path v-for="(x, i) in [13, 39, 58, 245, 261, 281]" :key="x" :d="pinePath" :transform="`translate(${x} ${i % 2 ? 109 : 115}) scale(${i % 2 ? 1.15 : .8})`" /></g>
        </template>

        <template v-else-if="chapter === 'meeting'">
          <path d="M0 68h12v-8h12v-10h15v-9h11v-9h15v-8h10v8h12v10h16v11h17v10h19v7h21v-12h16v-9h12v-10h12v-9h18v9h16v9h13v9h23v10h30v63H0Z" fill="#79aaa8" />
          <path d="M27 52h12V41h11v-9h15v-8h10v8h12v10h16v11H85v-6h-7v-7h-8v8h-9v8h-9v-7H39v6H27Zm149-1h12V39h12v-9h18v9h16v9h13v9h-21v-6h-10v-8h-8v7h-11v7h-13v3h-8Z" fill="#edf2cf" />
          <path d="M0 73h15v-5h18v-7h16v5h19v8h20v-3h21v7h32v-4h34v-5h14v-6h15v5h16v7h27v-6h19v7h34v54H0Z" fill="#439b91" />
          <path d="M0 81h300v21H0Z" fill="#75c9b2" />
          <path d="M0 86h45v2H0Zm72 5h60v2H72Zm77-7h23v2h-23Zm41 10h72v1h-72Zm67-10h43v2h-43Z" fill="#ccedba" />
          <path d="M0 94h39v3h33v-2h22v4h32v2h59v-3h19v-4h21v-4h43v3h32v37H0Z" fill="#70a94f" />
          <path d="M0 101h31v-3h25v3h36v4h33v4h89v-7h37v-6h49v34H0Z" fill="#497c4a" />
          <path d="M0 113h62v-3h71v-3h51v2h55v-3h61v9h-66v4h-42v-2h-53v3H77v3H0Z" fill="#efc583" />
          <path d="M0 121h52v-3h31v4h60v-3h43v2h31v-4h49v-3h34v16H0Z" fill="#38684a" />
          <g fill="#2d6255"><path v-for="(x, i) in [14, 27, 44, 61, 247, 262, 285, 294]" :key="x" :d="pinePath" :transform="`translate(${x} ${i % 2 ? 103 : 99}) scale(${[1.55, .93, 1.26][i % 3]})`" /></g>
          <path :d="grassDetails" fill="#d4c876" />
        </template>

        <template v-else-if="chapter === 'footprint'">
          <path d="M0 66h14v-7h19v-6h13V42h16v-7h17v7h12v8h16v10h17v7h19v-8h16v-8h17v-9h12v-7h19v7h22v12h14v7h22v-5h20v-8h15v82H0Z" fill="#a365a4" />
          <path d="M0 84h15V73h21v-8h27v8h20v7h25v8h27v-6h29v-4h24v8h31v-6h20V68h19v-6h22v6h20v62H0Z" fill="#754d88" />
          <g fill="#553660"><path v-for="(x, i) in footprintTrees" :key="x" :d="pinePath" :transform="`translate(${x} ${i % 2 ? 112 : 106}) scale(${[1.28, .84, 1.55][i % 3]})`" /></g>
          <path d="M0 111h29v-6h18v5h15v7h177v-6h17v-7h20v3h24v23H0Z" fill="#4f355f" />
          <path d="M0 117h40v3h52v-3h42v-4h39v3h53v4h41v-4h33v5h-31v4h-44v-3h-52v-3h-39v4H92v3H39v-4H0Z" fill="#e6a28d" />
          <path d="M2 127h30v1H2Zm67-13h13v1H69Zm47 13h28v1h-28Zm67-15h20v1h-20Zm29 15h28v1h-28Zm54-15h20v1h-20Z" fill="#d680a1" />
        </template>

        <template v-else-if="chapter === 'compute'">
          <!-- Stepped roofs and chimney stacks sit below the readings. -->
          <path d="M0 65h13v-9h13V27h7v-5h11v5h5v38h11V50h13v-7h20v8h13v20h17v25h51V80h17V69h15V44h17v-7h18v7h11v21h11V30h6v-4h12v4h6v25h13v75H0Z" fill="#855073" />
          <path d="M0 78h16v-8h17v-8h24v8h20v9h21v7h25v14h56V86h28v-8h16v-9h25v-8h22v7h18v8h12v54H0Z" fill="#603e67" />
          <path d="M30 28h15v4H30Zm239 3h14v4h-14ZM42 67h15v4H42Zm176 13h22v3h-22ZM74 48h18v3H74Z" fill="#dd8f83" />
          <path d="M0 92h22v-4h64v7h128v-6h53v5h33v5h-36v-5h-47v6H83v-7H25v4H0Z" fill="#c17b84" />
          <path class="factory-window" d="M9 83h4v3H9Zm10-6h4v3h-4Zm18-1h4v3h-4Zm8 0h4v3h-4Zm9 0h4v3h-4Zm13 7h5v3h-5Zm12 0h5v3h-5Zm20-29h3v4h-3Zm85 40h8v2h-8Zm24-3h4v3h-4Zm18-6h4v3h-4Zm10 0h4v3h-4Zm11-3h4v3h-4Zm12-10h4v3h-4Zm9 0h4v3h-4Zm10 0h4v3h-4Zm13 10h4v3h-4Z" fill="#ffc284" />
          <path class="factory-window" d="M36 18h3v2h-3Zm239 4h3v2h-3ZM61 64h2v2h-2Zm189-7h2v2h-2Z" fill="#ffe8af" style="--delay: -.9s" />
          <path d="M0 103h43v-4h32v5h45v3h63v-3h37v-5h40v3h40v28H0Z" fill="#50324e" />
          <path d="M0 110h300v2H0Zm0 12h300v2H0Z" fill="#b87781" />
          <path :d="hazardStripe" fill="#e89a5a" />
        </template>

        <template v-else-if="chapter === 'model'">
          <path d="M0 53h34v7h22v8h24v17h140V68h24v-8h22v-7h34v77H0Z" fill="#273858" />
          <path d="M0 63h35v7h19v7h14v15h164V77h14v-7h19v-7h35v8h-32v7h-19v7h-12v14H63V85H51v-7H32v-7H0Z" fill="#475981" />
          <path d="M0 95h30v-4h22v8h200v-8h22v4h26v35H0Z" fill="#253454" />
          <path d="M0 108h300v22H0Z" fill="#181f3b" />
          <path d="M0 108h300v2H0Zm8 13h43v2H8Zm53-5h35v2H61Zm148 0h31v2h-31Zm42 5h39v2h-39Z" fill="#609fb3" />
          <path d="M41 112h16v2H41Zm202 0h16v2h-16Zm-110 12h34v2h-34Z" fill="#83ddc9" />
        </template>

        <template v-else-if="chapter === 'highlights'">
          <path d="M0 84h300v46H0Z" fill="#392f58" />
          <path d="M0 76h12v-9h11v12h13v-7h10v-9h12v-6h7v6h9v19h21v-11h17v-8h14v12h16v-7h10v-11h7v-7h3v7h10v10h11v12h14V69h17v-6h11v7h16v9h14V66h13v6h12v-8h16v66H0Z" fill="#3d3b68" />
          <path d="M0 99h300v31H0Z" fill="#292442" />
          <path d="M0 104h300v7H0Z" fill="#533b60" />
          <path d="M0 116h300v14H0Z" fill="#242544" />
          <path d="M8 120h40v2H8Zm56 3h24v2H64Zm43-3h21v2h-21Zm55 4h47v2h-47Zm58-4h39v2h-39Zm49 5h17v2h-17Z" fill="#775180" />
          <path class="city-light" :d="cityWindows" fill="#ffc58a" />
        </template>

        <template v-else-if="chapter === 'identity'">
          <path d="M0 43h15v11h14v10h13v10h15v9h15v11h155V83h16v-9h15V64h13V54h14V43h15v87H0Z" fill="#47305a" />
          <path d="M0 64h18v12h14v10h21v9h17v10h160V95h17v-9h22V76h13V64h18v66H0Z" fill="#30213f" />
          <path d="M0 100h44v5h39v5h131v-5h43v-5h43v30H0Z" fill="#261d37" />
          <path d="M0 115h300v2H0Zm43 8h51v2H43Zm161 0h51v2h-51Z" fill="#6a4c79" />
          <path d="M9 92h9v-6h5v-8h7v6h4v7h9v10H9Zm248 2h8v-7h6v-9h8v8h4v6h8v10h-34Z" fill="#775183" />
          <path d="M23 86v-8h7v6h4v7h-4v-5Zm248 1v-9h8v8h4v6h-5v-5Z" fill="#b17aab" />
        </template>

        <template v-else>
          <path d="M113 69V54h6V42h11v-8h12v-5h25v5h12v8h10v12h7v15Z" :fill="sunset.gold" />
          <path d="M111 62h87v2h-87Zm4 7h81v2h-81Z" :fill="sunset.peach" />
          <path d="M0 86h18v-7h17v-8h20v-6h18v-7h16v6h19v6h14v7h24v7h16v-6h23v-7h18v-6h25v-8h20v6h23v8h29v59H0Z" :fill="sunset.rose" />
          <path d="M0 92h26v-7h24v4h22v6h31v-7h22v5h39v-6h27v6h28v-6h29v-5h21v4h31v44H0Z" :fill="sunset.violet" />
          <path d="M0 116h28v-4h28v-5h24v-8h14v-8h16v-7h22v-8h37v4h15v7h18v8h15v7h22v6h31v5h30v17H0Z" :fill="sunset.deep" />
          <path d="M62 107h18v-8h14v-8h16v-7h22v-8h37v4h15v7h18v8h15v7h20v3h-22v-7h-16v-8h-17v-7h-15v-4h-33v8h-21v7H96v8H82v8H62Z" :fill="sunset.gold" />
          <path d="M0 122h47v-4h43v-4h37v7h50v-3h38v4h50v-4h35v12H0Z" :fill="sunset.ink" />
        </template>
      </svg>

      <svg class="pixel-actor" viewBox="62 0 176 130" preserveAspectRatio="xMidYMax meet" focusable="false">
        <template v-if="chapter === 'cover'">
          <path d="M117 114h67v2h-67Zm3-9h3v11h-3Zm14 0h3v10h-3Zm14 0h3v10h-3Zm14 0h3v10h-3Zm14 0h3v10h-3Zm-57 1h61v2h-61Z" fill="#a6788a" />
          <path d="M98 109h13v2H98Zm2-5h3v10h-3Zm8 0h3v10h-3Z" fill="#916686" />
          <g transform="translate(138 73) scale(2)">
            <g class="traveller"><path v-for="part in standing" :key="part.color" :d="part.d" :fill="part.color" /></g>
          </g>
        </template>

        <template v-else-if="chapter === 'meeting'">
          <path d="M182 99h35v3h-35Z" fill="#296a60" />
          <path d="M190 95V75h3V62h9v13h4v20Z" fill="#f6ddb5" />
          <path d="M198 63h4v13h4v19h-5V75h-3Z" fill="#bd9e87" />
          <path d="M188 65v-4h4v-4h10v4h4v4Zm7 30V83h7v12Z" fill="#85556d" />
          <g transform="translate(197 66)">
            <g class="windmill">
              <path d="M-2 2v-5h4v5Zm2-4v-15h2v15Zm2 3h15v2H2Zm-1 1v15h-2V2Zm-2-1h-15v-2h15Z" fill="#906a72" />
              <path d="M2-18h5v11H2ZM8 3h11v5H8ZM-7 8h5v11h-5Zm-12-15h11v5h-11Z" fill="#fff1c8" />
              <path d="M-2-2h5v5h-5Z" fill="#edab6b" />
            </g>
          </g>
          <path d="M98 111h28v1H98Z" fill="#bd996e" />
          <g transform="translate(99 72) scale(2)">
            <g class="waking"><path v-for="part in standing" :key="part.color" :d="part.d" :fill="part.color" /></g>
          </g>
          <path class="wake-star" :d="starPath" fill="#fff5c9" transform="translate(137 79)" />
        </template>

        <template v-else-if="chapter === 'footprint'">
          <path :d="starPath" fill="#ffe9a9" transform="translate(96 71) scale(.8)" />
          <path :d="starPath" fill="#fff0c6" transform="translate(198 82) scale(.9)" />
          <path :d="starPath" fill="#83e1d9" transform="translate(189 66) scale(.45)" />
          <g class="footprint-walk">
            <g transform="translate(131 52) scale(3)">
              <g class="footprint-stride">
                <path v-for="part in strideBody" :key="part.color" :d="part.d" :fill="part.color" />
                <g class="stride-left"><path v-for="part in strideLeft" :key="part.color" :d="part.d" :fill="part.color" /></g>
                <g class="stride-right"><path v-for="part in strideRight" :key="part.color" :d="part.d" :fill="part.color" /></g>
              </g>
            </g>
          </g>
          <path d="M91 104h3v3h-3Zm52-34h2v2h-2Zm72 25h2v2h-2Z" fill="#bd9bd5" />
        </template>

        <template v-else-if="chapter === 'compute'">
          <path d="M98 93h16v7h19v-7h34v7h24v-7h11v17H98Z" fill="#37233f" />
          <path d="M109 56h10v-6h36v6h10v37h-10v9h-36v-9h-10Z" fill="#ca8278" />
          <path d="M113 60h10v-4h28v4h10v29h-10v8h-28v-8h-10Z" fill="#422845" />
          <path d="M121 67h8v-5h17v5h8v16h-8v8h-17v-8h-8Z" fill="#654667" />
          <path class="core-energy" d="M124 70h6v-5h14v5h7v11h-7v6h-14v-6h-6Z" fill="#ffa567" />
          <path class="core-energy" d="M132 72h11v10h-11Z" fill="#fff2ad" />
          <path d="M100 74h9v12h-9Zm65-6h9v18h-9Zm-44 33h34v4h-34Z" fill="#e5a172" />
          <path d="M157 104h54v5h-54Z" fill="#835265" />
          <g transform="translate(178 77) scale(1.55)">
            <g class="engineer"><path v-for="part in standing" :key="part.color" :d="part.d" :fill="part.color" /></g>
          </g>
        </template>

        <template v-else-if="chapter === 'model'">
          <path d="M102 55h71v5h7v37h-7v6h-71v-6h-7V60h7Zm0 48h12v6h-12Zm61 0h12v6h-12Z" fill="#628ea9" />
          <path d="M104 60h65v4h5v30h-5v4h-65v-4h-4V64h4Z" fill="#151f37" />
          <g v-for="i in 5" :key="i" :transform="`translate(106 ${60 + i * 6})`">
            <path d="M0 0h58v4H0Z" fill="#415374" />
            <path d="M8 1h33v2H8Zm35 0h8v2h-8Z" fill="#263850" />
            <path class="signal-bar" d="M0 0h5v4H0Zm55 0h3v4h-3Z" :fill="i === 1 ? '#ffe29d' : '#78dace'" :style="{ '--delay': `${(i - 1) * 110}ms` }" />
          </g>
          <path d="M175 101h24v3h-24Z" fill="#72cbbf" />
          <g transform="translate(189 77) scale(1.55)">
            <g class="observer"><path v-for="part in standing" :key="part.color" :d="part.d" :fill="part.color" /></g>
          </g>
        </template>

        <template v-else-if="chapter === 'highlights'">
          <path d="M104 104V72h6v-6h29v-5h20v9h9v34Zm62 0V79h9v-7h27v32Z" fill="#6b496b" />
          <path d="M100 73h70v5h-70Zm6-9h34v4h-34Zm65 10h32v5h-32Z" fill="#a47183" />
          <path class="city-light" d="M111 82h13v9h-13Zm17 0h12v9h-12Zm27 0h8v9h-8Zm22 1h7v8h-7Zm11 0h8v8h-8Zm-75 13h11v8h-11Zm15 0h12v8h-12Zm50 0h17v8h-17Z" fill="#ffd194" />
          <path d="M144 82h7v22h-7Zm-43 22h66v4h-66Zm69 0h33v4h-33Z" fill="#372743" />
          <path d="M91 108V89h4v19Zm120 0V89h4v19Z" fill="#31243e" />
          <path class="city-light" d="M88 83h10v8H88Zm120 0h10v8h-10Z" fill="#ffd583" />
          <path class="city-light" d="M83 113h19v2H83Zm22 4h26v2h-26Zm101-4h17v2h-17Z" fill="#e2998f" />
          <g transform="translate(139 80) scale(1.55)">
            <path v-for="part in standing" :key="part.color" :d="part.d" :fill="part.color" />
          </g>
        </template>

        <template v-else-if="chapter === 'identity'">
          <path d="M114 106h15v-5h56v5h14v8h-85Z" fill="#76527f" />
          <path d="M109 111h95v5h-95Zm13 5h69v4h-69Z" fill="#4e3b61" />
          <g :data-chest="hasTitle ? 'open' : 'closed'">
            <g v-if="hasTitle" class="awarded">
              <path d="M140 78h4v-8h34v8h4v14h-42Z" fill="#a45b61" />
              <path d="M143 78h5v-5h27v5h4v11h-36Z" fill="#572b4a" />
              <path d="M146 80h9v-4h14v3h8v11h-31Z" fill="#ffc870" />
              <path :d="starPath" fill="#ffe29e" transform="translate(161 64) scale(1.6)" />
              <path :d="starPath" fill="#79e4d5" transform="translate(183 66) scale(.7)" />
              <path :d="starPath" fill="#f7b1a5" transform="translate(142 62) scale(.55)" />
            </g>
            <path v-else d="M139 86v-4h5v-4h33v4h5v4Z" fill="#a66d77" />
            <path d="M137 85h47v17h-4v4h-39v-4h-4Z" fill="#573443" />
            <path d="M140 88h41v12h-41Z" :fill="hasTitle ? '#bb745b' : '#8c5362'" />
            <path d="M142 86h4v16h-4Zm33 0h4v16h-4Zm-21 1h11v8h-11Z" :fill="hasTitle ? '#edaf6e' : '#c38c85'" />
            <path v-if="!hasTitle" d="M158 89h3v4h-3Z" fill="#4b3044" />
          </g>
          <g transform="translate(111 76) scale(1.55)">
            <path v-for="part in hasTitle ? waving : standing" :key="part.color" :d="part.d" :fill="part.color" />
          </g>
        </template>

        <template v-else>
          <path d="M171 79V55h3v24Zm3-24h14v3h8v4h-8v3h-14Z" :fill="sunset.mint" />
          <path d="M177 64h12v-2h7v2h-8v2h-11Z" fill="#5ab3bc" />
          <path d="M132 78h31v2h-31Z" fill="#ca8e80" />
          <g transform="translate(133 38) scale(2)">
            <g v-if="active" class="wave-idle"><path v-for="part in standing" :key="part.color" :d="part.d" :fill="part.color" /></g>
            <g class="wave-raise"><path v-for="part in waving" :key="part.color" :d="part.d" :fill="part.color" /></g>
          </g>
          <path :d="starPath" :fill="sunset.cream" transform="translate(125 42) scale(.7)" />
        </template>
      </svg>
    </div>
  </div>
</template>

<script setup lang="ts">
import { pixelPaths, robotStanding, robotWaving, starPath, sunset, type AnnualPixelChapter } from './annualPixelArt'

defineProps<{ chapter: AnnualPixelChapter; active: boolean; hasTitle: boolean }>()

const standing = pixelPaths(robotStanding)
const waving = pixelPaths(robotWaving)
const strideBody = pixelPaths(robotStanding.filter(({ y }) => y < 18))
const strideLeft = pixelPaths(robotStanding.filter(({ x, y }) => y >= 18 && x < 7))
const strideRight = pixelPaths(robotStanding.filter(({ x, y }) => y >= 18 && x >= 7))
const pinePath = 'M-1-23h2v4h2v4h2v4h2v4h3v3h-8v4h-4v-4h-8v-3h3v-4h2v-4h2v-4h2Z'
const clouds = [[13, 100, 1.15], [72, 113, .58], [-9, 133, 1.1], [245, 88, .65], [299, 110, 1.1], [273, 140, .85]]
const stars = [[14, 21, .5], [277, 16, .57], [41, 44, .35], [253, 57, .48], [13, 92, .42], [280, 91, .61], [19, 129, .38], [258, 143, .45], [94, 151, .35], [217, 159, .34]]
const factorySparks = [[20, 95, .45], [274, 87, .55], [33, 125, .35], [279, 129, .4], [48, 146, .5], [254, 148, .35]]
const footprintTrees = [7, 23, 34, 56, 67, 92, 209, 230, 247, 259, 280, 296]
const stardust = Array.from({ length: 54 }, (_, i) => `M${(i * 47 + 11) % 299} ${(i * i * 7 + i * 31 + 11) % 178}h.65v.65h-.65Z`).join('')
const grassDetails = Array.from({ length: 42 }, (_, i) => `M${(i * 41 + 3) % 298} ${103 + i * 13 % 26}h2v1h-2Z`).join('')
const hazardStripe = Array.from({ length: 30 }, (_, i) => `M${i * 10} 113h4v3h-4Z`).join('')
const cityWindows = Array.from({ length: 28 }, (_, i) => `M${(i * 17 + 8) % 293} ${78 + i * 11 % 18}h2v2h-2Z`).join('')
</script>

<style scoped>
.pixel-scene {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
  background: var(--sky);
}
.pixel-scene svg { display: block; width: 100%; height: 100%; shape-rendering: crispEdges; }
.pixel-sky, .pixel-land, .pixel-actor { position: absolute; inset: 0; }
.pixel-ground {
  position: absolute;
  inset-inline: 0;
  bottom: 0;
  height: var(--annual-ground-height, clamp(7rem, 28cqh, 16rem));
}
.scene-cover .pixel-ground, .scene-meeting .pixel-ground {
  height: var(--annual-ground-height, clamp(10rem, 43cqh, 24rem));
}
.scene-cover {
  --sky: linear-gradient(#b5b8e5 0%, #d5c2e1 34%, #ffd7a9 68%, #f5a798 83%, #403454 100%);
  --cloud: #fff2d1;
  --cloud-shadow: #f2bfd2;
}
.scene-meeting {
  --sky: linear-gradient(#9ed1d4 0%, #c0e4df 34%, #eef0c7 69%, #a8c992 86%, #437051 100%);
  --cloud: #f6f4d9;
  --cloud-shadow: #c5dfd8;
}
.scene-footprint { --sky: linear-gradient(#171538 0%, #251e4b 25%, #372562 64%, #6e4381 85%, #dd8fa6 100%); }
.scene-compute {
  --sky: radial-gradient(ellipse at 50% 108%, #f5ab85 0%, #ce7f80 14%, #8c5477 37%, transparent 68%),
    linear-gradient(#302038, #49304e 58%, #714969);
}
.scene-model { --sky: linear-gradient(#10192f, #1d2d4a 58%, #2e4968 85%, #26344e); }
.scene-highlights { --sky: linear-gradient(#121632, #242450 56%, #604777 89%, #b07a91); }
.scene-identity { --sky: linear-gradient(#201728, #37263d 59%, #604270 87%, #452f58); }
.scene-save {
  --sky: linear-gradient(#211937 0%, #34234f 46%, #875391 69%, #c5789a 82%, #f3a28c 92%, #ffcf8d 100%);
  --cloud: #c6809c;
  --cloud-shadow: #9d6490;
}
.wave-idle { visibility: hidden; }
.windmill { transform-box: view-box; }

@media (prefers-reduced-motion: no-preference) {
  .scene-active .cloud-drift { animation: cloud-pass 12s steps(12) var(--delay) infinite alternate; }
  .scene-active .sky-star { animation: shimmer 2.2s steps(2) var(--delay) infinite alternate; }
  .scene-active .dawn-sun { animation: sunrise .86s steps(11) both; }
  .scene-active .traveller { animation: set-out .95s steps(8) both; }
  /* Eight footfalls through the calendar's staggered 12-month light-up. */
  .scene-active .footprint-walk { animation: cross-footpath 1.16s steps(16) both; }
  .scene-active .footprint-stride { animation: step-body .29s steps(1) 4; }
  .scene-active .stride-left { animation: step-left .29s steps(1) 4; }
  .scene-active .stride-right { animation: step-right .29s steps(1) 4; }
  .scene-active .windmill { animation: sail 14s steps(32) infinite; }
  .scene-active .waking { animation: wake 1.2s steps(5) both; }
  .scene-active .wake-star { animation: reveal-pixels .5s steps(3) .5s backwards; }
  .scene-active .observer { animation: idle 1.8s steps(2) infinite alternate; }
  .scene-active .engineer { animation: approach .65s steps(5) both; }
  .scene-active .core-energy { animation: charge 2.7s steps(5) infinite alternate; }
  .scene-active .factory-window { animation: charge 2.3s steps(4) var(--delay, 0s) infinite alternate; }
  .scene-active .signal-bar { animation: signal .32s steps(5) var(--delay) both; }
  .scene-active .city-light { animation: lights-on .9s steps(4) both; }
  .scene-active .awarded { animation: reveal-pixels .6s steps(4) both; }
  .scene-active .wave-idle { animation: wave-idle 1.6s steps(1) 3; }
  .scene-active .wave-raise { animation: wave-raise 1.6s steps(1) 3; }
}

@keyframes cloud-pass { to { transform: translateX(10px); } }
@keyframes shimmer { from { opacity: .4; } }
@keyframes sunrise { from { transform: translateY(40px); } }
@keyframes set-out { 0% { transform: translateX(-18px); } 40% { transform: translate(-10px, -2px); } 70% { transform: translate(-5px, -1px); } }
@keyframes cross-footpath { from { transform: translateX(-64px); } }
@keyframes step-body { 25%, 75% { transform: translateY(-1px); } 0%, 50%, 100% { transform: none; } }
@keyframes step-left { 0% { transform: translate(1px, -1px); } 50%, 100% { transform: none; } }
@keyframes step-right { 0%, 100% { transform: none; } 50% { transform: translate(1px, -1px); } }
@keyframes sail { to { transform: rotate(360deg); } }
@keyframes wake { 0% { transform: translate(0, 2px); opacity: .7; } 65% { transform: translate(0, -2px); } }
@keyframes reveal-pixels { from { opacity: 0; translate: 0 4px; } }
@keyframes idle { from { transform: translateY(-1px); } }
@keyframes approach { from { transform: translateX(5px); } }
@keyframes charge { from { opacity: .45; } }
@keyframes signal { from { opacity: .1; } }
@keyframes lights-on { from { opacity: .12; } }
@keyframes wave-idle { 0% { visibility: visible; } 45%, 100% { visibility: hidden; } }
@keyframes wave-raise { 0% { visibility: hidden; } 45%, 100% { visibility: visible; } }
</style>
