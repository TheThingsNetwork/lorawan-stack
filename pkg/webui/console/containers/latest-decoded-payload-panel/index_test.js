// Copyright © 2026 The Things Network Foundation, The Things Industries B.V.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import React from 'react'
import ReactDOM from 'react-dom'
import { act } from 'react-dom/test-utils'
import { IntlProvider } from 'react-intl'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router-dom'

import LatestDecodedPayloadPanel, { getUplinkMessage, hasDecodedPayload } from '.'

jest.mock('@ttn-lw/lib/selectors/env', () => ({
  selectApplicationConfig: () => ({
    documentation_base_url: 'https://www.thethingsindustries.com/docs',
  }),
  selectApplicationRootPath: () => '/console',
  selectAssetsRootPath: () => '/assets',
  selectDocumentationUrlConfig: () => 'https://www.thethingsindustries.com/docs',
  selectSupportLinkConfig: () => '',
}))

jest.mock('@ttn-lw/components/code-editor', () => {
  // eslint-disable-next-line react/prop-types
  const MockCodeEditor = ({ value }) => <pre data-testid="code-editor">{value}</pre>
  return MockCodeEditor
})

jest.mock('@ttn-lw/components/modal/portalled', () => {
  // eslint-disable-next-line react/prop-types
  const MockPortalledModal = ({ visible, children }) => (visible ? <div>{children}</div> : null)
  return MockPortalledModal
})

const createMockStore = () => {
  const state = {
    devices: { entities: {} },
    deviceRepository: { brands: { list: [] }, models: {} },
    ui: { fetching: {} },
    userPreferences: { consolePreferences: { console_theme: 'CONSOLE_THEME_LIGHT' } },
  }

  return {
    getState: () => state,
    subscribe: () => () => {},
    dispatch: jest.fn(),
  }
}

const createEvent = (data, overrides = {}) => ({
  name: 'as.up.data.forward',
  time: '2025-07-15T10:35:04Z',
  unique_id: 'evt-1',
  identifiers: [{ device_ids: { device_id: 'dev-1' } }],
  data,
  ...overrides,
})

describe('<LatestDecodedPayloadPanel />', () => {
  let container
  let consoleErrorSpy

  beforeEach(() => {
    container = document.createElement('div')
    document.body.appendChild(container)
    consoleErrorSpy = jest.spyOn(console, 'error')
  })

  afterEach(() => {
    act(() => {
      ReactDOM.unmountComponentAtNode(container)
    })
    container.remove()
    container = null
    consoleErrorSpy.mockRestore()
  })

  const renderPanel = events => {
    act(() => {
      ReactDOM.render(
        <Provider store={createMockStore()}>
          <MemoryRouter>
            <IntlProvider locale="en" messages={{}}>
              <LatestDecodedPayloadPanel
                appId="test-app"
                events={events}
                shortCutLinkPath="/applications/test-app/data"
              />
            </IntlProvider>
          </MemoryRouter>
        </Provider>,
        container,
      )
    })
  }

  const clickNormalizedToggle = () => {
    const normalizedButton = Array.from(container.querySelectorAll('button')).find(
      btn => btn.textContent === 'Normalized',
    )
    expect(normalizedButton).toBeDefined()
    act(() => {
      normalizedButton.click()
    })
  }

  it('ignores non-uplink ApplicationUp events', () => {
    renderPanel([
      createEvent(
        { '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUp', downlink_sent: {} },
        { name: 'as.down.data.sent', unique_id: 'evt-down' },
      ),
      createEvent(
        { '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUp', join_accept: {} },
        { name: 'as.up.join.forward', unique_id: 'evt-join' },
      ),
    ])

    expect(container.textContent).toContain('No recent activity')
    expect(consoleErrorSpy).not.toHaveBeenCalled()
  })

  it('hides the normalized toggle when normalized_payload has no displayable measurements', () => {
    renderPanel([
      createEvent({
        '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUp',
        uplink_message: { decoded_payload: { temperature: 22.5 }, normalized_payload: [] },
      }),
    ])

    expect(container.textContent).toContain('"temperature": 22.5')
    expect(container.textContent).not.toContain('Normalized')

    renderPanel([
      createEvent({
        '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUp',
        uplink_message: {
          decoded_payload: { temperature: 22.5 },
          normalized_payload: [{}, { soil: {} }],
        },
      }),
    ])

    expect(container.textContent).not.toContain('Normalized')
    expect(consoleErrorSpy).not.toHaveBeenCalled()
  })

  it('renders direct ApplicationUplink events with metadata and normalized payload', () => {
    renderPanel([
      createEvent(
        {
          '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUplink',
          f_cnt: 12,
          decoded_payload: { temp: 19.5 },
          normalized_payload: [{ air: { temperature: 19.5 } }],
          rx_metadata: [{ rssi: -91, snr: 6.5 }],
        },
        { name: 'as.up.data.normalize.warning', unique_id: 'evt-warn' },
      ),
    ])

    expect(container.textContent).toContain('12 up')
    expect(container.textContent).toContain('-91dBm RSSI')
    expect(container.textContent).toContain('6.5dBm SNR')

    clickNormalizedToggle()

    expect(container.textContent).toContain('19.5°C')
    expect(consoleErrorSpy).not.toHaveBeenCalled()
  })

  it('skips as.up.normalized.forward and renders multi-measurement payloads when toggled', () => {
    renderPanel([
      createEvent(
        {
          '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUp',
          uplink_normalized: { normalized_payload: { battery: 3.01 } },
        },
        { name: 'as.up.normalized.forward', unique_id: 'evt-norm' },
      ),
      createEvent(
        {
          '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUp',
          uplink_message: {
            f_cnt: 42,
            decoded_payload: { TempC_SHT: 22.5, TempC_DS: 18.2 },
            normalized_payload: [
              { air: { location: 'indoor', temperature: 22.5 } },
              { air: { location: 'outdoor', temperature: 18.2 }, battery: 3.01 },
            ],
          },
        },
        { name: 'as.up.data.forward', unique_id: 'evt-up' },
      ),
    ])

    expect(container.textContent).toContain('"TempC_SHT": 22.5')
    expect(container.textContent).toContain('42 up')

    clickNormalizedToggle()

    expect(container.textContent).toContain('22.5°C')
    expect(container.textContent).toContain('18.2°C')
    expect(container.textContent).toContain('3.01V')
    expect(consoleErrorSpy).not.toHaveBeenCalled()
  })
})

describe('LatestDecodedPayloadPanel uplink helpers', () => {
  it('extracts uplink_message from ApplicationUp and direct ApplicationUplink events', () => {
    const uplinkMessage = { decoded_payload: { temp: 22 } }
    const directUplink = {
      '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUplink',
      decoded_payload: { temp: 20 },
    }

    expect(
      getUplinkMessage({
        '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUp',
        uplink_message: uplinkMessage,
      }),
    ).toBe(uplinkMessage)
    expect(getUplinkMessage(directUplink)).toBe(directUplink)
  })

  it('ignores non-uplink events', () => {
    expect(hasDecodedPayload(undefined)).toBe(false)
    expect(
      hasDecodedPayload({
        '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUp',
        uplink_normalized: { normalized_payload: {} },
      }),
    ).toBe(false)
    expect(
      hasDecodedPayload({
        '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUplinkNormalized',
        normalized_payload: { air: { temperature: 22 } },
      }),
    ).toBe(false)
  })
})
