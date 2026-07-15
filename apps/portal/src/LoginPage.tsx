import React, { useState } from 'react';
import { Button, Card, Form, Input, message, Space, Tabs, Typography } from 'antd';
import { AuthServiceClient } from '@plantx/kit-sdk-api/auth';
import { createClient } from '@plantx/kit-sdk-api';
import { useI18n } from './i18n';
import { LocaleSwitch } from './components/LocaleSwitch';

interface LoginPageProps {
  onLogin: (token: string) => void;
}

const authClient = new AuthServiceClient(createClient({ baseURL: '/api' }));

type LoginFormValues = {
  username: string;
  password: string;
};

type RegisterFormValues = {
  username: string;
  password: string;
  confirmPassword: string;
  tenant_id?: string;
  email?: string;
  display_name?: string;
};

export function LoginPage({ onLogin }: LoginPageProps) {
  const [activeTab, setActiveTab] = useState<'login' | 'register'>('login');
  const [loading, setLoading] = useState(false);
  const { t } = useI18n();

  const handleLogin = async (values: LoginFormValues) => {
    setLoading(true);
    try {
      const data = await authClient.login({
        username: values.username,
        password: values.password,
      });
      onLogin(data.access_token);
    } catch (err) {
      message.error(err instanceof Error ? err.message : t('login.failed'));
    } finally {
      setLoading(false);
    }
  };

  const handleRegister = async (values: RegisterFormValues) => {
    setLoading(true);
    try {
      const data = await authClient.register({
        username: values.username,
        password: values.password,
        tenant_id: values.tenant_id,
        email: values.email,
        display_name: values.display_name,
      });
      message.success(t('login.registerSuccess'));
      onLogin(data.access_token);
    } catch (err) {
      message.error(err instanceof Error ? err.message : t('login.failed'));
    } finally {
      setLoading(false);
    }
  };

  const loginItems = [
    {
      key: 'login',
      label: t('login.login'),
      children: (
        <Form layout="vertical" onFinish={handleLogin} autoComplete="off">
          <Form.Item
            label={t('login.username')}
            name="username"
            rules={[{ required: true, message: t('login.usernameRequired') }]}
          >
            <Input placeholder={t('login.usernamePlaceholder')} />
          </Form.Item>
          <Form.Item
            label={t('login.password')}
            name="password"
            rules={[{ required: true, message: t('login.passwordRequired') }]}
          >
            <Input.Password placeholder={t('login.passwordPlaceholder')} />
          </Form.Item>
          <Form.Item>
            <Button type="primary" htmlType="submit" loading={loading} block>
              {t('login.submit')}
            </Button>
          </Form.Item>
        </Form>
      ),
    },
    {
      key: 'register',
      label: t('login.register'),
      children: (
        <Form layout="vertical" onFinish={handleRegister} autoComplete="off">
          <Form.Item
            label={t('login.username')}
            name="username"
            rules={[{ required: true, message: t('login.usernameRequired') }]}
          >
            <Input placeholder={t('login.usernamePlaceholder')} />
          </Form.Item>
          <Form.Item
            label={t('login.password')}
            name="password"
            rules={[{ required: true, message: t('login.passwordRequired') }]}
          >
            <Input.Password placeholder={t('login.passwordPlaceholder')} />
          </Form.Item>
          <Form.Item
            label={t('login.confirmPassword')}
            name="confirmPassword"
            dependencies={['password']}
            rules={[
              { required: true, message: t('login.confirmPasswordRequired') },
              ({ getFieldValue }) => ({
                validator(_, value) {
                  if (!value || getFieldValue('password') === value) {
                    return Promise.resolve();
                  }
                  return Promise.reject(new Error(t('login.passwordMismatch')));
                },
              }),
            ]}
          >
            <Input.Password placeholder={t('login.passwordPlaceholder')} />
          </Form.Item>
          <Form.Item label={t('login.email')} name="email">
            <Input type="email" />
          </Form.Item>
          <Form.Item label={t('login.displayName')} name="display_name">
            <Input />
          </Form.Item>
          <Form.Item label={t('login.tenantId')} name="tenant_id">
            <Input />
          </Form.Item>
          <Form.Item>
            <Button type="primary" htmlType="submit" loading={loading} block>
              {t('login.registerSubmit')}
            </Button>
          </Form.Item>
        </Form>
      ),
    },
  ];

  return (
    <>
      <div style={{ position: 'absolute', top: 16, right: 16 }}>
        <LocaleSwitch />
      </div>
      <Space direction="vertical" align="center" style={{ width: '100%', paddingTop: 80 }}>
        <Typography.Title level={3}>{t('login.title')}</Typography.Title>
        <Card style={{ width: 400 }}>
          <Tabs
            activeKey={activeTab}
            onChange={(key) => setActiveTab(key as 'login' | 'register')}
            items={loginItems}
          />
        </Card>
      </Space>
    </>
  );
}
