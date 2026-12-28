import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  type MockedObject,
  vi,
} from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { SettingsMCP } from './mcp';
import { I18nService } from '../../../services/i18n.service';
import { MCPConfigResult, Wails } from '../../../services/wails';
import { detectChanges, whenStable } from '../../../../testing/fixture';

describe('SettingsMCP', () => {
  let fixture: ComponentFixture<SettingsMCP>;
  let component: SettingsMCP;
  let wailsSpy: MockedObject<Wails>;

  function result(overrides: Partial<MCPConfigResult> = {}): MCPConfigResult {
    return {
      success: true,
      message: 'MCP configuration loaded.',
      config: {
        configPath: '/home/tester/.config/fileforge/mcp.json',
        allowedRoots: ['/home/tester/Exports'],
        allow: ['tool.audio.', 'tool.pdf.merge'],
        deny: ['tool.files.', 'tool.pdf.protect', 'tool.pdf.sign'],
        defaults: {
          allow: [
            'tool.audio.',
            'tool.doc.',
            'tool.image.',
            'tool.pdf.',
            'tool.video.',
          ],
          deny: ['tool.files.', 'tool.pdf.protect', 'tool.pdf.sign'],
        },
        serveCommand: 'fileforge-cli mcp serve',
      },
      ...overrides,
    };
  }

  beforeEach(async () => {
    wailsSpy = {
      getMCPConfig: vi.fn().mockName('Wails.getMCPConfig'),
      openDirectoryDialog: vi.fn().mockName('Wails.openDirectoryDialog'),
      addMCPRoot: vi.fn().mockName('Wails.addMCPRoot'),
      removeMCPRoot: vi.fn().mockName('Wails.removeMCPRoot'),
      allowMCPTool: vi.fn().mockName('Wails.allowMCPTool'),
      denyMCPTool: vi.fn().mockName('Wails.denyMCPTool'),
      resetMCPGrants: vi.fn().mockName('Wails.resetMCPGrants'),
    } as unknown as MockedObject<Wails>;
    wailsSpy.getMCPConfig.mockResolvedValue(result());
    wailsSpy.openDirectoryDialog.mockResolvedValue('/home/tester/Photos');
    wailsSpy.addMCPRoot.mockImplementation((path: string) =>
      Promise.resolve(
        result({
          config: {
            ...result().config,
            allowedRoots: [...(result().config.allowedRoots ?? []), path],
          },
        }),
      ),
    );
    wailsSpy.removeMCPRoot.mockResolvedValue(
      result({ config: { ...result().config, allowedRoots: [] } }),
    );
    wailsSpy.allowMCPTool.mockResolvedValue(result());
    wailsSpy.denyMCPTool.mockResolvedValue(result());
    wailsSpy.resetMCPGrants.mockResolvedValue(result());

    await TestBed.configureTestingModule({
      imports: [SettingsMCP],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(SettingsMCP);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);
  });

  afterEach(() => {
    TestBed.inject(I18nService).setLocale('en');
  });

  function text(): string {
    return (fixture.nativeElement as HTMLElement).textContent ?? '';
  }

  function buttonsByText(label: string): HTMLButtonElement[] {
    const buttons = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ) as HTMLButtonElement[];

    return buttons.filter((button) => button.textContent?.trim() === label);
  }

  function buttonByText(label: string, index = 0): HTMLButtonElement {
    return buttonsByText(label)[index];
  }

  it('renders the config path, folders, grants, defaults and command', () => {
    expect(text()).toContain('/home/tester/.config/fileforge/mcp.json');
    expect(text()).toContain('/home/tester/Exports');
    expect(text()).toContain('tool.pdf.merge');
    expect(text()).toContain('tool.files.');
    expect(text()).toContain('tool.video.');
    expect(text()).toContain('fileforge-cli mcp serve');
  });

  it('adds and removes an allowed folder through the folder picker', async () => {
    buttonByText('Add folder').click();
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.openDirectoryDialog).toHaveBeenCalled();
    expect(wailsSpy.addMCPRoot).toHaveBeenCalledTimes(1);
    expect(wailsSpy.addMCPRoot).toHaveBeenCalledWith('/home/tester/Photos');
    expect(text()).toContain('/home/tester/Photos');

    const remove = fixture.nativeElement.querySelector(
      '[aria-label="Remove /home/tester/Photos from the allowed folders"]',
    ) as HTMLButtonElement;
    remove.click();
    await whenStable(fixture);

    expect(wailsSpy.removeMCPRoot).toHaveBeenCalledTimes(1);

    expect(wailsSpy.removeMCPRoot).toHaveBeenCalledWith('/home/tester/Photos');
  });

  it('adds and removes an allow entry', async () => {
    const input = fixture.nativeElement.querySelector(
      '#settings-mcp-allow-input',
    ) as HTMLInputElement;
    input.value = 'tool.pdf.split';
    input.dispatchEvent(new Event('input'));
    detectChanges(fixture);

    buttonByText('Add', 0).click();
    await whenStable(fixture);

    expect(wailsSpy.allowMCPTool).toHaveBeenCalledTimes(1);

    expect(wailsSpy.allowMCPTool).toHaveBeenCalledWith('tool.pdf.split');

    const remove = fixture.nativeElement.querySelector(
      '[aria-label="Remove tool.pdf.merge from the Allow list"]',
    ) as HTMLButtonElement;
    remove.click();
    await whenStable(fixture);

    expect(wailsSpy.denyMCPTool).toHaveBeenCalledTimes(1);

    expect(wailsSpy.denyMCPTool).toHaveBeenCalledWith('tool.pdf.merge');
  });

  it('adds and removes a deny entry', async () => {
    const input = fixture.nativeElement.querySelector(
      '#settings-mcp-deny-input',
    ) as HTMLInputElement;
    input.value = 'tool.pdf.merge';
    input.dispatchEvent(new Event('input'));
    detectChanges(fixture);

    buttonByText('Add', 1).click();
    await whenStable(fixture);

    expect(wailsSpy.denyMCPTool).toHaveBeenCalledTimes(1);

    expect(wailsSpy.denyMCPTool).toHaveBeenCalledWith('tool.pdf.merge');

    wailsSpy.allowMCPTool.mockClear();
    const remove = fixture.nativeElement.querySelector(
      '[aria-label="Remove tool.files. from the Deny list"]',
    ) as HTMLButtonElement;
    remove.click();
    await whenStable(fixture);

    expect(wailsSpy.allowMCPTool).toHaveBeenCalledTimes(1);

    expect(wailsSpy.allowMCPTool).toHaveBeenCalledWith('tool.files.');
  });

  it('asks for confirmation before resetting the grants', async () => {
    buttonByText('Reset to defaults').click();
    detectChanges(fixture);

    const dialog = (fixture.nativeElement as HTMLElement).querySelector(
      '[role="dialog"]',
    );
    expect(dialog?.textContent).toContain('Reset tool grants');
    expect(wailsSpy.resetMCPGrants).not.toHaveBeenCalled();

    component.cancelResetConfirm();
    detectChanges(fixture);
    expect(wailsSpy.resetMCPGrants).not.toHaveBeenCalled();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();

    buttonByText('Reset to defaults').click();
    detectChanges(fixture);
    buttonByText('Reset grants').click();
    await whenStable(fixture);

    expect(wailsSpy.resetMCPGrants).toHaveBeenCalled();
  });

  it('shows the restart note with the exact serve command', () => {
    expect(text()).toContain('Restart the MCP client');
    expect(text()).toContain('There is no daemon');
    expect(text()).toContain('fileforge-cli mcp serve');
  });

  it('renders a localized error when the configuration cannot be read', async () => {
    wailsSpy.getMCPConfig.mockResolvedValue(
      result({
        success: false,
        message: 'The MCP configuration could not be read: permission denied',
        code: 'EXEC_IO_TRANSIENT',
        detailCode: 'MCP_CONFIG_IO_ERROR',
      }),
    );

    await component.refresh();
    detectChanges(fixture);

    const alert = fixture.nativeElement.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain(
      'The MCP configuration could not be read or saved.',
    );
    expect(alert?.textContent).toContain('permission denied');
  });

  it('shows a typed error when an entry is invalid', async () => {
    const input = fixture.nativeElement.querySelector(
      '#settings-mcp-allow-input',
    ) as HTMLInputElement;
    input.value = 'not-a-tool';
    input.dispatchEvent(new Event('input'));
    wailsSpy.allowMCPTool.mockResolvedValue(
      result({
        success: false,
        message: 'tool grant "not-a-tool" must start with "tool."',
        code: 'VALIDATION_INVALID_INPUT',
        detailCode: 'MCP_GRANT_INVALID',
      }),
    );

    buttonByText('Add').click();
    await whenStable(fixture);
    detectChanges(fixture);

    const alert = fixture.nativeElement.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('The tool grant is not valid.');
    expect(input.value).toBe('not-a-tool');
  });
});
